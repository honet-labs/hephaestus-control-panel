-- Duplicate indexes: each of these duplicates a UNIQUE index that already
-- covers the same column, so they cost writes (login, user edit, subnet edit)
-- and buy nothing.
DROP INDEX IF EXISTS idx_user_sessions_token;
DROP INDEX IF EXISTS idx_users_username;
DROP INDEX IF EXISTS idx_ipam_subnets_cidr;
DROP INDEX IF EXISTS idx_status_pages_slug;

-- oid_registry is only ever read by primary key (`oid = ANY(...)` in the SNMP
-- fallback) or dumped in full. The name/mib_name lookups never had a caller,
-- yet kept 54 MB of index updated on every MIB import of ~300k rows.
DROP INDEX IF EXISTS idx_oid_registry_name;
DROP INDEX IF EXISTS idx_oid_registry_lower_name;
DROP INDEX IF EXISTS idx_oid_registry_lower_oid;
DROP INDEX IF EXISTS idx_oid_registry_mib_name;
