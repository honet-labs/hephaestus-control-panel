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
- Frontend: self-hosted fonts, single axios module, axios CVE fixed.
- Vendor MIB licensing documented in `NOTICE`.
- Engine and panel run as uid/gid 10001 with the Docker socket group added; the
  image is unprivileged apart from that group membership.
- Vendor MIB tree removed from git; the image downloads the pack from
  `honet-labs/hephaestus-mibs` (`MIB_PACK_URL`).
- The initial schema carries the MFA, e-mail and `email_tokens` columns, so a
  database created from scratch no longer misses them until the pre-migration
  upgrade runs.
- Background load is bounded: the engine skips container queries when Prometheus
  has no container series, polls every 60s by default, asks OpenSearch for
  cluster health once a minute instead of every 20s evaluation, resolves OIDs
  through indexed ancestor lookups instead of a 300k-row scan, and public status
  pages are cached for 10s. UI pollers pause in hidden tabs.
- Router split: `cmd/server/main.go` is wiring only, one `internal/router/*.go`
  file per module.
- Numbered migrations (`upgrade_NNNNNN_*.sql`), applied in filename order, so
  two branches can add schema changes without colliding.
- `.agents/` is local-only and gitignored; history rewritten to drop it along
  with `server/` and the MIB tree.
- Prettier reformat plus ESLint flat config, type-check and spec validation are
  CI gates; vitest covers `web/src`.
- `docs/openapi.yaml` describes the stable core (auth, connections, HAProxy,
  WireGuard) and is linted in CI.
- Table-driven tests for `RequirePermission`/`RequireAnyPermission`/`RequireRole`
  and a PostgreSQL repository test for the fail-closed credential path.
- `docs/openapi.yaml` also covers Docker, monitoring instances, visual reports,
  SNMP, backups, Prometheus, events, status pages, Vaultwarden, IPAM, topology,
  remote hosts, server inventory, the user/role settings and OpenSearch
  connections with real per-field schemas, and lists
  every remaining route through the `ModuleResult` envelope; the spec lint runs
  on every PR. Events, status pages, Vaultwarden, container management,
  monitoring instances, IPAM, topology, remote hosts, server inventory, the
  user/role settings and the OpenSearch connection form read their types from
  the generated file.
- `web/src/types/api.ts` is generated from the spec by `npm run gen:api`, CI
  fails when it is stale, and the HAProxy and WireGuard views use the generated
  connection type instead of a local copy.
- `web/src/components/ConfirmDialog.vue` is the shared confirmation modal; the
  WireGuard and HAProxy views use it instead of their own copy.
- `web/src/components/Toast.vue` and `EmptyState.vue` are the shared notice and
  empty-list surfaces; the RemoteHost and WireGuard views use them.

## Deferred (with plan)

1. **Extract shared UI components.** `ConfirmDialog`, `Toast` and `EmptyState`
   exist and are adopted by the views that had copies. A generic `Modal` and
   `DataTable` were dropped on purpose: each dialog and table differs enough that
   a wrapper would only add indirection.
2. **Split oversized views/services.** `monitoring_instance_service.go` is
   split into instance CRUD, polling, Docker polling, Prometheus queries, live
   metrics, remote polling and history; `RemoteHostView` lost its protocol
   rules, terminal appearance, session persistence, reconnect pacing, tab
   clustering and firewall presets to `lib/`, and `OpenSearchClusterView` lost
   its share-link, shard and index-table helpers (filter, sort, CSV). Still
   oversized: `RemoteHostView`, `OpenSearchClusterView` and `BackupView` (~6.6k,
   ~5.6k and ~5.4k lines). One extraction per PR; no behaviour change.
3. **Widen test coverage.** Middleware, the fail-closed credential path, the SSH
   connection routes and repository, and the monitoring-instance, Docker
   connection, topology-sheet and settings user/role CRUD routes are covered;
   most other handlers and repositories are not. Next: a repository suite per module, then the
   remaining handler routes.
4. **TypeScript API types** in the remaining views. Generation is wired and the
   HAProxy, WireGuard, Events, Status Pages, Vaultwarden, container-management,
   IPAM, topology, remote-host, inventory, settings, status-page and
   monitoring-instance views use it, and the OpenSearch view takes its
   connection and query-result shapes from it. `ConnectionsView` keeps ad-hoc
   shapes because it merges seven heterogeneous modules into one registry, so a
   single generated type would not describe it. A view is migrated only once its
   module is typed, so the generated file never has to be bypassed.
5. **Extend `docs/openapi.yaml`** beyond the fully typed modules. Every
   registered route is now listed with method, path and query parameters. The
   Docker, monitoring, reports, SNMP, backups, Prometheus, events, status pages,
   Vaultwarden, IPAM, topology, remote host, inventory, settings and the
   OpenSearch connection payloads have real schemas; the OpenSearch cluster
   health, node, index, shard and recovery bodies stay pass-through because they
   are the upstream JSON. Connection sharing for Grafana, Prometheus, Zabbix,
   Docker and SSH still uses the `ModuleResult` envelope; a per-field schema is
   added there when a view starts reading those fields, so the spec never
   describes shapes nobody consumes.
