# Contributing to Hephaestus Control Panel

## Local development

The quickest path needs only Docker for PostgreSQL:

```bash
cp .env.example .env               # set APP_ENCRYPTION_KEY: openssl rand -hex 32
make dev                           # PostgreSQL + backend + Vite dev server
```

A fresh database has no users; the panel shows first-run setup, where you create
the admin account. Nothing is seeded with sample data, so lists start empty.

Backend and frontend can also run as two processes:

```bash
# terminal 1
go run ./cmd/server

# terminal 2
cd web && npm ci && npm run dev
```

`make build` compiles the frontend into `web/dist` and the Go binary. The full
stack runs with `docker compose up -d --build`.

Run the checks CI runs before opening a pull request:

```bash
gofmt -l ./cmd ./internal          # must print nothing
golangci-lint run ./...            # config in .golangci.yml
go build ./... && go vet ./... && go test ./...
cd web && npm run typecheck && npm test
cd web && npm audit --omit=dev
```

`make verify` runs the backend format, lint and tests. Install
[golangci-lint](https://golangci-lint.run/) v2.16 or newer before opening a PR;
the pinned version runs in CI.

## Adding a module or permission key

A module touches these places; the first one is the source of truth.

1. `internal/core/features/features.go` — add the feature key, label, and the
   default OPERATOR/VIEWER permission.
2. `internal/services/` + `internal/handlers/` — the implementation.
3. `cmd/server/main.go` — register the routes behind
   `middleware.RequirePermission("<key>", "read"|"manage")`.
4. `web/src/lib/appServices.ts` if the module is a catalog card, and
   `SYSTEM_FEATURES` in `web/src/views/SettingsView.vue` so the key can be
   granted from the role editor.
5. `web/src/router/index.ts`, `web/src/layouts/AppLayout.vue`, and the
   breadcrumb group map in `web/src/components/PageBreadcrumb.vue`.

`go test ./internal/core/features/` fails when the frontend catalog drifts from
the registry, so a forgotten Grant/App Services entry is caught in CI. Stored
roles receive newly added keys with their default permission on the next boot
(`UserRepository.SynchronizeFeaturePermissions`).

## Database changes

`internal/database/migrations/000001_init_schema.sql` is the baseline schema.
Incremental changes live in `internal/database/migrations/upgrade_NNNNNN_<name>.sql`,
one file per change, applied once per database and tracked in `schema_migrations`.
Add the next free number (`upgrade_000003_...`); never edit a file that has
already shipped, and never reuse a number.

Every statement must stay idempotent (`IF NOT EXISTS`, `ON CONFLICT`) so a
partially applied upgrade can be retried.

## Secrets

`APP_ENCRYPTION_KEY` (64 hex characters, `openssl rand -hex 32`) must be set
before setup completes. The engine refuses to boot an installed panel without a
non-default key because every stored credential is encrypted with it. Changing
the key makes existing secrets unreadable; re-enter them through the UI.

## Tests

Backend logic that can be tested without a database or SSH belongs in a pure
package (parsers, validators, renderers) with a `_test.go` next to it. Examples:
`internal/services/wireguard_service_test.go`, `haproxy_service_test.go`, and
`internal/core/features/features_test.go`.
