-- ==============================================================================
-- Hephaestus PostgreSQL Database Schema Initial Migration (v2.0 / Go Refactor)
-- Tables: 24 (Comprehensive configuration, credentials, topology, and logs)
-- ==============================================================================

-- 1. AppConfig - Key-value store for app settings (setup_completed, etc.)
CREATE TABLE IF NOT EXISTS app_config (
    key VARCHAR(100) PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 2. SystemRoles - Available user roles with granular feature permissions
CREATE TABLE IF NOT EXISTS system_roles (
    id SERIAL PRIMARY KEY,
    name VARCHAR(50) UNIQUE NOT NULL,
    description VARCHAR(255),
    permissions JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_default BOOLEAN DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE system_roles ADD COLUMN IF NOT EXISTS permissions JSONB DEFAULT '{}'::jsonb;

-- 3. Users - Local user accounts
CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    username VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(50) DEFAULT 'operator',
    force_password_change BOOLEAN DEFAULT false,
    mfa_enabled BOOLEAN DEFAULT false,
    mfa_secret TEXT DEFAULT '',
    mfa_last_step BIGINT DEFAULT 0,
    email TEXT DEFAULT '',
    email_verified BOOLEAN DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Email verification tokens, issued when an address is added or changed.
CREATE TABLE IF NOT EXISTS email_tokens (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token VARCHAR(255) UNIQUE NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    used_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_email_tokens_user_id ON email_tokens(user_id);

-- 4. UserSessions - Active user login sessions
CREATE TABLE IF NOT EXISTS user_sessions (
    id SERIAL PRIMARY KEY,
    user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
    token VARCHAR(255) UNIQUE NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 5. ActivityLogs - Audit trail of all system actions
CREATE TABLE IF NOT EXISTS activity_logs (
    id SERIAL PRIMARY KEY,
    timestamp TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    module VARCHAR(100) NOT NULL,
    action VARCHAR(100) NOT NULL,
    details TEXT,
    status VARCHAR(50) DEFAULT 'SUCCESS',
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    ip_address VARCHAR(45) DEFAULT ''
);

-- 6. GrafanaConfigs - Stores Grafana server connection profiles
CREATE TABLE IF NOT EXISTS grafana_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    host VARCHAR(255) NOT NULL,
    token TEXT NOT NULL,
    datasource_uid VARCHAR(100) NOT NULL,
    is_active BOOLEAN DEFAULT false,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_grafana_configs_user_id ON grafana_configs(user_id);
CREATE TABLE IF NOT EXISTS zabbix_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    host VARCHAR(255) NOT NULL,
    api_token TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN DEFAULT false,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_zabbix_configs_user_id ON zabbix_configs(user_id);

CREATE TABLE IF NOT EXISTS zabbix_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES zabbix_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);

CREATE TABLE IF NOT EXISTS grafana_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES grafana_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_grafana_shares_config_id ON grafana_shares(config_id);
CREATE INDEX IF NOT EXISTS idx_grafana_shares_user_id ON grafana_shares(user_id);

-- 7. PrometheusConfigs - Stores Prometheus server connection profiles
CREATE TABLE IF NOT EXISTS prometheus_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    mode VARCHAR(50) NOT NULL DEFAULT 'local',
    path VARCHAR(255) NOT NULL DEFAULT '/etc/prometheus/prometheus.yml',
    reload_url VARCHAR(255) NOT NULL DEFAULT 'http://localhost:9090/-/reload',
    ssh_host VARCHAR(255),
    ssh_port INTEGER DEFAULT 22,
    ssh_user VARCHAR(255),
    ssh_auth VARCHAR(50) DEFAULT 'password',
    ssh_password TEXT,
    ssh_key TEXT,
    is_active BOOLEAN DEFAULT false,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_prometheus_configs_user_id ON prometheus_configs(user_id);

CREATE TABLE IF NOT EXISTS prometheus_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES prometheus_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_prometheus_shares_config_id ON prometheus_shares(config_id);
CREATE INDEX IF NOT EXISTS idx_prometheus_shares_user_id ON prometheus_shares(user_id);

-- 8. MonitoringViews - Dashboard slideshow configurations
CREATE TABLE IF NOT EXISTS monitoring_views (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    interval INTEGER NOT NULL DEFAULT 10,
    mode VARCHAR(50) NOT NULL DEFAULT 'slideshow',
    panels JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 9. QueryPanels - Saved query configurations for data explorer
CREATE TABLE IF NOT EXISTS query_panels (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    datasource_type VARCHAR(50) NOT NULL,
    datasource_uid VARCHAR(100) NOT NULL,
    time_range_from VARCHAR(50) DEFAULT 'now-1h',
    time_range_to VARCHAR(50) DEFAULT 'now',
    step VARCHAR(50) DEFAULT '1m',
    columns JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 10. UptimeKumaConfigs - Uptime Kuma server connection profiles
CREATE TABLE IF NOT EXISTS uptime_kuma_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    url VARCHAR(255) NOT NULL,
    username VARCHAR(255) NOT NULL,
    password TEXT NOT NULL,
    is_active BOOLEAN DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 11. DataPrepperConfigs - Data Prepper pipeline connection profiles
CREATE TABLE IF NOT EXISTS dataprepper_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    mode VARCHAR(10) NOT NULL DEFAULT 'local',
    pipelines_dir TEXT NOT NULL DEFAULT '/opt/data-prepper/pipelines',
    reload_url TEXT,
    ssh_host VARCHAR(255),
    ssh_port INTEGER DEFAULT 22,
    ssh_user VARCHAR(255),
    ssh_auth VARCHAR(20) DEFAULT 'password',
    ssh_password TEXT,
    ssh_key TEXT,
    is_active BOOLEAN DEFAULT false,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_dataprepper_configs_user_id ON dataprepper_configs(user_id);

CREATE TABLE IF NOT EXISTS dataprepper_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES dataprepper_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_dataprepper_shares_config_id ON dataprepper_shares(config_id);
CREATE INDEX IF NOT EXISTS idx_dataprepper_shares_user_id ON dataprepper_shares(user_id);

-- 12. OpenSearchConfigs - OpenSearch cluster connection profiles
CREATE TABLE IF NOT EXISTS opensearch_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    host VARCHAR(255) NOT NULL,
    port INTEGER NOT NULL DEFAULT 9200,
    username VARCHAR(255) NOT NULL,
    password TEXT NOT NULL DEFAULT '',
    use_ssl BOOLEAN DEFAULT false,
    verify_ssl BOOLEAN DEFAULT true,
    is_active BOOLEAN DEFAULT false,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_opensearch_configs_user_id ON opensearch_configs(user_id);

CREATE TABLE IF NOT EXISTS opensearch_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES opensearch_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_opensearch_shares_config_id ON opensearch_shares(config_id);
CREATE INDEX IF NOT EXISTS idx_opensearch_shares_user_id ON opensearch_shares(user_id);

-- 13. ImportedMibs - SNMP MIB modules imported into the system
CREATE TABLE IF NOT EXISTS imported_mibs (
    name VARCHAR(255) PRIMARY KEY,
    node_count INTEGER NOT NULL DEFAULT 0,
    imported_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 14. OidRegistry - OID definitions extracted from imported MIBs
CREATE TABLE IF NOT EXISTS oid_registry (
    oid VARCHAR(255) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    mib_name VARCHAR(255) NOT NULL REFERENCES imported_mibs(name) ON DELETE CASCADE,
    syntax VARCHAR(255),
    access VARCHAR(255),
    description TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 15. RemoteHostConfigs - SSH host configurations for terminal access
CREATE TABLE IF NOT EXISTS remote_host_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    host VARCHAR(255) NOT NULL,
    port INTEGER DEFAULT 22,
    username VARCHAR(255) NOT NULL,
    auth_type VARCHAR(20) DEFAULT 'password',
    password TEXT,
    ssh_key TEXT,
    group_name VARCHAR(255) DEFAULT 'Default',
    tags TEXT[] DEFAULT '{}',
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS group_name VARCHAR(255) DEFAULT 'Default';
ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS tags TEXT[] DEFAULT '{}';
CREATE INDEX IF NOT EXISTS idx_remote_host_configs_user_id ON remote_host_configs(user_id);

-- 15b. RemoteHostShares - Multi-user access sharing for remote hosts
CREATE TABLE IF NOT EXISTS remote_host_shares (
    id VARCHAR(50) PRIMARY KEY,
    host_id VARCHAR(50) NOT NULL REFERENCES remote_host_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(host_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_remote_host_shares_host_id ON remote_host_shares(host_id);
CREATE INDEX IF NOT EXISTS idx_remote_host_shares_user_id ON remote_host_shares(user_id);

-- 15c. RemoteHostFirewallRules - Firewall access control rules per host
CREATE TABLE IF NOT EXISTS remote_host_firewall_rules (
    id VARCHAR(50) PRIMARY KEY,
    host_id VARCHAR(50) NOT NULL REFERENCES remote_host_configs(id) ON DELETE CASCADE,
    protocol VARCHAR(20) NOT NULL DEFAULT 'ALL',
    port_range VARCHAR(50) NOT NULL DEFAULT 'ALL',
    source_ip VARCHAR(50) NOT NULL DEFAULT '0.0.0.0/0',
    action VARCHAR(20) NOT NULL DEFAULT 'ALLOW',
    description TEXT DEFAULT '',
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_remote_host_firewall_rules_host_id ON remote_host_firewall_rules(host_id);

-- 16. TopologySheets - Workspace sheets for organizing topology maps
CREATE TABLE IF NOT EXISTS topology_sheets (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    sort_order INTEGER DEFAULT 0,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_topology_sheets_user_id ON topology_sheets(user_id);

CREATE TABLE IF NOT EXISTS topology_sheet_shares (
    id VARCHAR(50) PRIMARY KEY,
    sheet_id INTEGER NOT NULL REFERENCES topology_sheets(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(sheet_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_topology_sheet_shares_sheet_id ON topology_sheet_shares(sheet_id);
CREATE INDEX IF NOT EXISTS idx_topology_sheet_shares_user_id ON topology_sheet_shares(user_id);

-- 17. TopologyDevices - Manually added or auto-discovered network devices
CREATE TABLE IF NOT EXISTS topology_devices (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    ip_address VARCHAR(45) NOT NULL,
    device_type VARCHAR(50) DEFAULT 'unknown',
    status VARCHAR(20) DEFAULT 'unknown',
    sources TEXT[] DEFAULT '{}',
    labels JSONB DEFAULT '{}',
    interfaces JSONB DEFAULT '[]',
    sheet_id INTEGER REFERENCES topology_sheets(id) ON DELETE SET NULL,
    x DOUBLE PRECISION,
    y DOUBLE PRECISION,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 18. TopologyEdges - Connections between devices
CREATE TABLE IF NOT EXISTS topology_edges (
    id SERIAL PRIMARY KEY,
    source_id VARCHAR(50) NOT NULL REFERENCES topology_devices(id) ON DELETE CASCADE,
    target_id VARCHAR(50) NOT NULL REFERENCES topology_devices(id) ON DELETE CASCADE,
    label VARCHAR(100),
    source_label VARCHAR(100),
    target_label VARCHAR(100),
    edge_type VARCHAR(50) DEFAULT 'ethernet',
    sheet_id INTEGER REFERENCES topology_sheets(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT topology_edges_sheet_source_target_key UNIQUE (source_id, target_id, sheet_id)
);

-- 19. TopologyPending - Persist scan results before adding to map
CREATE TABLE IF NOT EXISTS topology_pending (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_data JSONB NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 20. DevicePingResults - ICMP ping results for topology devices
CREATE TABLE IF NOT EXISTS device_ping_results (
    device_id VARCHAR(50) PRIMARY KEY REFERENCES topology_devices(id) ON DELETE CASCADE,
    ip VARCHAR(45) NOT NULL,
    reachable BOOLEAN DEFAULT false,
    latency_ms DOUBLE PRECISION,
    checked_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 21. BackupDatabaseConfigs - Database connections for backup
CREATE TABLE IF NOT EXISTS backup_database_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    db_type VARCHAR(50) NOT NULL,
    host VARCHAR(255) NOT NULL,
    port INTEGER NOT NULL,
    username VARCHAR(255) NOT NULL,
    password TEXT NOT NULL,
    database_name VARCHAR(255) NOT NULL,
    ssh_host VARCHAR(255),
    ssh_port INTEGER DEFAULT 22,
    ssh_user VARCHAR(255),
    ssh_auth VARCHAR(20) DEFAULT 'password',
    ssh_password TEXT,
    ssh_key TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 22. BackupDestinations - Storage destinations for backups
CREATE TABLE IF NOT EXISTS backup_destinations (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    dest_type VARCHAR(50) NOT NULL,
    config JSONB NOT NULL DEFAULT '{}',
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 23. BackupHistory - Backup execution history
CREATE TABLE IF NOT EXISTS backup_history (
    id VARCHAR(50) PRIMARY KEY,
    db_config_id VARCHAR(50) REFERENCES backup_database_configs(id) ON DELETE SET NULL,
    destination_id VARCHAR(50) REFERENCES backup_destinations(id) ON DELETE SET NULL,
    db_name VARCHAR(255) NOT NULL,
    db_type VARCHAR(50) NOT NULL,
    dest_type VARCHAR(50) NOT NULL,
    filename VARCHAR(500) NOT NULL,
    file_size BIGINT DEFAULT 0,
    status VARCHAR(50) NOT NULL DEFAULT 'running',
    error_message TEXT,
    started_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    completed_at TIMESTAMP WITH TIME ZONE
);

-- 24. BackupSchedules - Automated backup scheduling
CREATE TABLE IF NOT EXISTS backup_schedules (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    schedule_type VARCHAR(20) DEFAULT 'database',
    db_config_id VARCHAR(50) REFERENCES backup_database_configs(id) ON DELETE SET NULL,
    db_config_ids TEXT[] DEFAULT '{}',
    docker_connection_id VARCHAR(50),
    container_ids TEXT[] DEFAULT '{}',
    stop_during_backup BOOLEAN DEFAULT false,
    destination_id VARCHAR(50) REFERENCES backup_destinations(id) ON DELETE CASCADE,
    cron_expression VARCHAR(100) NOT NULL,
    is_active BOOLEAN DEFAULT true,
    last_run TIMESTAMP WITH TIME ZONE,
    next_run TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 25. OpenTelemetryConfigs - OpenTelemetry Collector host connection & remote config profiles
CREATE TABLE IF NOT EXISTS opentelemetry_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    tags TEXT[] DEFAULT '{}',
    ssh_host VARCHAR(255) NOT NULL,
    ssh_port INTEGER DEFAULT 22,
    ssh_user VARCHAR(255) NOT NULL DEFAULT 'root',
    ssh_auth VARCHAR(50) NOT NULL DEFAULT 'password',
    ssh_password TEXT,
    ssh_key TEXT,
    config_path VARCHAR(255) NOT NULL DEFAULT '/etc/otelcol-contrib/config.yaml',
    service_name VARCHAR(100) NOT NULL DEFAULT 'otelcol-contrib',
    reload_mode VARCHAR(50) NOT NULL DEFAULT 'restart',
    last_status VARCHAR(50) DEFAULT 'unknown',
    is_active BOOLEAN DEFAULT true,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_opentelemetry_configs_user_id ON opentelemetry_configs(user_id);

CREATE TABLE IF NOT EXISTS opentelemetry_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES opentelemetry_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_opentelemetry_shares_config_id ON opentelemetry_shares(config_id);
CREATE INDEX IF NOT EXISTS idx_opentelemetry_shares_user_id ON opentelemetry_shares(user_id);

CREATE TABLE IF NOT EXISTS opentelemetry_config_history (
    id VARCHAR(50) PRIMARY KEY,
    otel_config_id VARCHAR(50) REFERENCES opentelemetry_configs(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    created_by VARCHAR(100),
    change_summary VARCHAR(255),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS dataprepper_pipeline_history (
    id VARCHAR(50) PRIMARY KEY,
    instance_id VARCHAR(50) NOT NULL,
    pipeline_file VARCHAR(255) NOT NULL,
    content TEXT NOT NULL,
    created_by VARCHAR(100),
    change_summary VARCHAR(255),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_dp_history_instance_file ON dataprepper_pipeline_history(instance_id, pipeline_file);

-- 26. VaultwardenConfigs - Vaultwarden / Bitwarden service integration configuration
CREATE TABLE IF NOT EXISTS vaultwarden_configs (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL DEFAULT 'Vaultwarden',
    server_url TEXT NOT NULL,
    email VARCHAR(255) NOT NULL,
    master_password_encrypted TEXT NOT NULL,
    is_active BOOLEAN DEFAULT true,
    last_synced_at TIMESTAMP WITH TIME ZONE,
    cached_ciphers JSONB DEFAULT '[]'::jsonb,
    cached_folders JSONB DEFAULT '[]'::jsonb,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_vaultwarden_configs_user_id ON vaultwarden_configs(user_id);

CREATE TABLE IF NOT EXISTS vaultwarden_shares (
    id VARCHAR(50) PRIMARY KEY,
    config_id VARCHAR(50) NOT NULL REFERENCES vaultwarden_configs(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(config_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_vaultwarden_shares_config_id ON vaultwarden_shares(config_id);
CREATE INDEX IF NOT EXISTS idx_vaultwarden_shares_user_id ON vaultwarden_shares(user_id);

-- 27. DockerConnections - Docker host / engine connections (Local socket, Remote SSH, TCP)
CREATE TABLE IF NOT EXISTS docker_connections (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    host_type VARCHAR(50) NOT NULL DEFAULT 'local',
    socket_path VARCHAR(255) DEFAULT '/var/run/docker.sock',
    tcp_url VARCHAR(255),
    remote_host_id VARCHAR(50) REFERENCES remote_host_configs(id) ON DELETE SET NULL,
    ssh_host VARCHAR(255),
    ssh_port INTEGER DEFAULT 22,
    ssh_user VARCHAR(255),
    ssh_auth VARCHAR(50) DEFAULT 'password',
    ssh_password_encrypted TEXT,
    ssh_key_encrypted TEXT,
    is_active BOOLEAN DEFAULT true,
    is_default BOOLEAN DEFAULT false,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    visibility VARCHAR(20) NOT NULL DEFAULT 'private',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_docker_connections_user_id ON docker_connections(user_id);

CREATE TABLE IF NOT EXISTS docker_connection_shares (
    id VARCHAR(50) PRIMARY KEY,
    connection_id VARCHAR(50) NOT NULL REFERENCES docker_connections(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permission VARCHAR(20) NOT NULL DEFAULT 'read',
    shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(connection_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_docker_conn_shares_conn_id ON docker_connection_shares(connection_id);
CREATE INDEX IF NOT EXISTS idx_docker_conn_shares_user_id ON docker_connection_shares(user_id);

-- 28. VisualReports - Visual reporting documents and metrics dashboards
CREATE TABLE IF NOT EXISTS visual_reports (
    id VARCHAR(50) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT DEFAULT '',
    mode VARCHAR(50) NOT NULL DEFAULT 'document',
    page_orientation VARCHAR(20) NOT NULL DEFAULT 'portrait',
    header_config JSONB NOT NULL DEFAULT '{"title": "System Utilization Report", "subtitle": "", "showDate": true, "logoText": "HEPHAESTUS"}'::jsonb,
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 29. VisualReportWidgets - Chart and table widget components in reports
CREATE TABLE IF NOT EXISTS visual_report_widgets (
    id VARCHAR(50) PRIMARY KEY,
    report_id VARCHAR(50) NOT NULL REFERENCES visual_reports(id) ON DELETE CASCADE,
    page_number INTEGER NOT NULL DEFAULT 1,
    title VARCHAR(255) NOT NULL,
    chart_type VARCHAR(50) NOT NULL DEFAULT 'line',
    source_type VARCHAR(50) NOT NULL DEFAULT 'opensearch',
    source_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    time_range VARCHAR(50) NOT NULL DEFAULT '24h',
    theme VARCHAR(50) DEFAULT 'default',
    width_percent INTEGER NOT NULL DEFAULT 50,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 30. StatusPages - Uptime status page publisher configurations
CREATE TABLE IF NOT EXISTS status_pages (
    id VARCHAR(50) PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    slug VARCHAR(100) UNIQUE NOT NULL,
    description TEXT DEFAULT '',
    footer_text TEXT DEFAULT '',
    theme VARCHAR(20) DEFAULT 'auto',
    refresh_interval INTEGER DEFAULT 60,
    is_public BOOLEAN DEFAULT true,
    is_published BOOLEAN DEFAULT true,
    show_tags BOOLEAN DEFAULT true,
    custom_css TEXT DEFAULT '',
    user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 31. StatusPageGroups - Functional group categorizations in a status page
CREATE TABLE IF NOT EXISTS status_page_groups (
    id VARCHAR(50) PRIMARY KEY,
    page_id VARCHAR(50) NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    sort_order INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 32. StatusPageItems - Monitored service items connected to HCP data sources
CREATE TABLE IF NOT EXISTS status_page_items (
    id VARCHAR(50) PRIMARY KEY,
    page_id VARCHAR(50) NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    group_id VARCHAR(50) REFERENCES status_page_groups(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    source_type VARCHAR(50) NOT NULL,
    source_id VARCHAR(100),
    source_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    description VARCHAR(255) DEFAULT '',
    sort_order INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 33. StatusPageIncidents - Active or past operational incidents and maintenance notices
CREATE TABLE IF NOT EXISTS status_page_incidents (
    id VARCHAR(50) PRIMARY KEY,
    page_id VARCHAR(50) NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'investigating',
    severity VARCHAR(50) NOT NULL DEFAULT 'minor',
    message TEXT NOT NULL,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- ==============================================================================
-- INDEXES FOR PERFORMANCE
-- ==============================================================================
CREATE INDEX IF NOT EXISTS idx_status_pages_slug ON status_pages(slug);
CREATE INDEX IF NOT EXISTS idx_status_pages_is_public ON status_pages(is_public);
CREATE INDEX IF NOT EXISTS idx_status_page_groups_page_id ON status_page_groups(page_id);
CREATE INDEX IF NOT EXISTS idx_status_page_items_page_id ON status_page_items(page_id);
CREATE INDEX IF NOT EXISTS idx_status_page_items_group_id ON status_page_items(group_id);
CREATE INDEX IF NOT EXISTS idx_status_page_incidents_page_id ON status_page_incidents(page_id);
CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);
CREATE INDEX IF NOT EXISTS idx_user_sessions_token ON user_sessions(token);
CREATE INDEX IF NOT EXISTS idx_activity_logs_timestamp ON activity_logs(timestamp DESC);
ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS ip_address VARCHAR(45) DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_activity_logs_user_id ON activity_logs(user_id);
CREATE INDEX IF NOT EXISTS idx_grafana_configs_is_active ON grafana_configs(is_active) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_prometheus_configs_is_active ON prometheus_configs(is_active) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_uptime_kuma_configs_is_active ON uptime_kuma_configs(is_active) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_opensearch_configs_is_active ON opensearch_configs(is_active) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_dataprepper_configs_is_active ON dataprepper_configs(is_active) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_oid_registry_mib_name ON oid_registry(mib_name);
CREATE INDEX IF NOT EXISTS idx_oid_registry_name ON oid_registry(name);
CREATE INDEX IF NOT EXISTS idx_oid_registry_lower_name ON oid_registry(lower(name));
CREATE INDEX IF NOT EXISTS idx_oid_registry_lower_oid ON oid_registry(lower(oid));
CREATE INDEX IF NOT EXISTS idx_topology_devices_ip ON topology_devices(ip_address);
CREATE INDEX IF NOT EXISTS idx_topology_devices_sheet ON topology_devices(sheet_id);
CREATE INDEX IF NOT EXISTS idx_topology_edges_source ON topology_edges(source_id);
CREATE INDEX IF NOT EXISTS idx_topology_edges_target ON topology_edges(target_id);
CREATE INDEX IF NOT EXISTS idx_topology_edges_sheet ON topology_edges(sheet_id);
ALTER TABLE topology_pending ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_topology_pending_user ON topology_pending(user_id);
CREATE INDEX IF NOT EXISTS idx_backup_schedules_is_active ON backup_schedules(is_active) WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_backup_history_started_at ON backup_history(started_at DESC);
CREATE INDEX IF NOT EXISTS idx_otel_configs_ssh_host ON opentelemetry_configs(ssh_host);
CREATE INDEX IF NOT EXISTS idx_otel_config_history_config_id ON opentelemetry_config_history(otel_config_id);
CREATE INDEX IF NOT EXISTS idx_visual_reports_user_id ON visual_reports(user_id);
CREATE INDEX IF NOT EXISTS idx_visual_report_widgets_report_id ON visual_report_widgets(report_id);
CREATE INDEX IF NOT EXISTS idx_visual_report_widgets_page ON visual_report_widgets(report_id, page_number);

-- ==============================================================================
-- SEED DEFAULT DATA
-- ==============================================================================
ALTER TABLE system_roles ADD COLUMN IF NOT EXISTS permissions JSONB DEFAULT '{}'::jsonb;

INSERT INTO system_roles (name, description, is_default, permissions) VALUES 
    ('ADMIN', 'Full system administrator with unrestricted access', true, '{"*": "manage"}'::jsonb),
    ('OPERATOR', 'Operational user with read and manage access to monitoring, servers, and network', true, '{"dashboard": "manage", "remote_servers": "manage", "server_inventory": "manage", "network_topology": "manage", "ipam": "manage", "monitoring_instances": "manage", "backup": "manage", "connections": "manage", "snmp": "manage", "opensearch": "manage", "grok_debugger": "manage", "dataprepper_config": "manage", "prometheus_config": "manage", "opentelemetry_config": "manage", "slideshow": "manage", "security": "manage", "infrastructure": "manage", "reports": "manage", "status_pages": "manage", "settings": "manage"}'::jsonb),
    ('VIEWER', 'Read-only observer access across all monitoring and telemetry views', true, '{"dashboard": "read", "remote_servers": "read", "server_inventory": "read", "network_topology": "read", "ipam": "read", "monitoring_instances": "read", "backup": "none", "connections": "read", "snmp": "read", "opensearch": "read", "grok_debugger": "read", "dataprepper_config": "read", "prometheus_config": "read", "opentelemetry_config": "read", "slideshow": "read", "security": "none", "infrastructure": "read", "reports": "read", "status_pages": "read", "settings": "none"}'::jsonb)
ON CONFLICT (name) DO UPDATE SET 
    permissions = EXCLUDED.permissions,
    description = EXCLUDED.description;

-- Ensure master admin accounts have full ADMIN role
UPDATE users SET role = 'ADMIN' WHERE LOWER(username) IN ('admin', 'administrator', 'root') AND role != 'ADMIN';

INSERT INTO app_config (key, value) VALUES 
    ('setup_completed', 'false'),
    ('system_name', 'Hephaestus Control Panel (HCP)'),
    ('alert_telegram_enabled', 'false'),
    ('alert_discord_enabled', 'false')
ON CONFLICT (key) DO NOTHING;

INSERT INTO topology_sheets (name, sort_order) 
SELECT 'Tab 1', 0 
WHERE NOT EXISTS (SELECT 1 FROM topology_sheets);

-- Seed default local storage backup destination (points to persistent volume mounted to ./backups on host)
INSERT INTO backup_destinations (id, name, dest_type, config, is_active)
SELECT 'dest-local-default', 'Local Storage (Default)', 'local', '{"path": "/app/backups"}'::jsonb, true
WHERE NOT EXISTS (SELECT 1 FROM backup_destinations WHERE id = 'dest-local-default' OR (dest_type = 'local' AND (config->>'path' = '/app/backups' OR config->>'path' = '/opt/backups')));

-- Seed default local Docker socket connection
INSERT INTO docker_connections (id, name, host_type, socket_path, is_active, is_default)
SELECT 'docker-local-default', 'Local Docker Host', 'local', '/var/run/docker.sock', true, true
WHERE NOT EXISTS (SELECT 1 FROM docker_connections WHERE id = 'docker-local-default' OR is_default = true);

-- 34. SystemEvents - Operational events, threshold alerts, and incident tracking
CREATE TABLE IF NOT EXISTS system_events (
    id VARCHAR(50) PRIMARY KEY,
    source_type VARCHAR(50) NOT NULL,
    source_id VARCHAR(100) NOT NULL,
    source_name VARCHAR(255) NOT NULL,
    event_type VARCHAR(100) NOT NULL,
    severity VARCHAR(20) NOT NULL,
    title VARCHAR(255) NOT NULL,
    message TEXT NOT NULL,
    metadata JSONB DEFAULT '{}'::jsonb,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    started_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    resolved_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_system_events_status ON system_events(status);
CREATE INDEX IF NOT EXISTS idx_system_events_source ON system_events(source_type, source_id);
CREATE INDEX IF NOT EXISTS idx_system_events_started_at ON system_events(started_at DESC);
CREATE INDEX IF NOT EXISTS idx_system_events_severity ON system_events(severity);


