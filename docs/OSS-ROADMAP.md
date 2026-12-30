# Open source readiness roadmap

Audit of 2026-12-31. Items marked **done** are in this release. Everything else
is deliberately deferred because it changes runtime behaviour or needs a
multi-step refactor; each has a concrete next action.

## Done

- Fail-closed secret encryption/decryption for remote hosts and Vaultwarden.
- 20 unreachable functions removed; gofmt and golangci-lint clean.
- CI gates: gofmt, golangci-lint v2.16.0, existing vet/race/govulncheck/trivy/npm audit.
- `./server` binary untracked (`.gitignore`), removed from the working tree.
- CI actions pinned by SHA, PostgreSQL image pinned by digest, Dependabot added.
- `no-new-privileges` on all compose services.
- `SECURITY.md`, `CODE_OF_CONDUCT.md`, `CHANGELOG.md`, issue/PR templates.
- Frontend: self-hosted fonts, single axios module, Prettier, axios CVE fixed.
- Vendor MIB licensing documented in `NOTICE`.

## Deferred (with plan)

1. **Run containers as non-root.** The engine needs the Docker socket
   (root-equivalent) and writes to bind mounts, so this needs a socket proxy
   (`tecnativa/docker-socket-proxy`) plus a one-time `chown` of `data/`,
   `logs/` and `backups/` in `install.sh`, and a migration note for existing
   installs. Deferring avoids breaking running deployments.
2. **Vendor MIB tree.** `data/mibs` (12 MB, ~4.8k files) stays for now because
   dropping it breaks SNMP translation on fresh installs. Next step: publish a
   downloadable MIB pack, fetch it during install, and verify each vendor's
   redistribution terms before keeping it in git.
3. **Split `cmd/server/main.go` (351 routes) into per-module routers.** Pure
   move; needs a handler container struct. Do one module per PR to keep review
   small.
4. **Extract shared UI components** (`Modal`, `ConfirmDialog`, `DataTable`,
   `EmptyState`, `Toast`) and migrate views. Start with the WireGuard view, then
   HAProxy, then the four 5k-line views.
5. **Split oversized views/services** (`RemoteHostView` 6.2k lines,
   `OpenSearchClusterView` 5k, `monitoring_instance_service.go` 3.4k). One
   extraction per PR; no behaviour change.
6. **Numbered SQL migrations.** `upgrade.sql` + `currentUpgradeVersion` does not
   scale past a few contributors. Move to golang-migrate/goose, replay the
   current file as the baseline, then test a fresh install and an upgrade.
7. **OpenAPI spec.** Add `docs/openapi.yaml` for the stable core (auth, remote
   hosts, connections, WireGuard, HAProxy) and generate the client types.
   Generating for all 351 routes comes later.
8. **Testing.** Current coverage: services ~10%, handlers ~2%, repository ~0%.
   Add table-driven tests for auth/permission middleware, validator functions
   and one repository suite against the CI PostgreSQL service.
9. **Frontend lint.** Prettier is configured but the codebase has not been
   reformatted (large diff). Reformat in a dedicated PR, then add ESLint
   (flat config, vue + typescript) and gate it.
10. **TypeScript API types** generated from OpenAPI instead of ad-hoc interfaces
    in each view.
