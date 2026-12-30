# ADR 0001: Feature registry, one-shot migrations, SSH hosts from Connections

Date: 2026-12-30

## Context

Adding one module used to require touching eleven files, and the permission key
could be forgotten in the role JSONB, leaving the feature ungrantable. Every
boot also re-ran about 800 lines of `upgradeSQL`, which reset administrator
edits to role permissions and slowed startup. WireGuard and HAProxy listed
Remote Server entries as their targets even though hosts are managed from the
Connections page.

## Decision

- `internal/core/features` is the single registry of RBAC feature keys. Role
  bootstrap and `SynchronizeFeaturePermissions` read from it; a test checks the
  frontend catalogs against it.
- Incremental SQL lives in `migrations/upgrade.sql` and is applied once,
  recorded in `schema_migrations`. Role seeding uses `ON CONFLICT DO UPDATE`
  only for the description, so administrator permission edits survive restarts.
- Hosts for WireGuard and HAProxy are SSH Host entries created in Connections.
  They are stored in the existing remote host table, so both menus share one
  inventory and one credential store.
- Stored secrets fail loudly: encryption errors abort the save instead of
  silently writing plaintext, and SSH/sudo passwords travel over stdin instead
  of the command line.

## Consequences

- A new module needs a registry entry plus routes, not a role JSONB update.
- Changing `upgrade.sql` requires bumping `currentUpgradeVersion`.
- An admin must re-apply a permission only when they intentionally reset it.
- WireGuard/HAProxy still need the remote host permission to read the host list;
  custom roles must grant `remote_servers` read alongside the module.
