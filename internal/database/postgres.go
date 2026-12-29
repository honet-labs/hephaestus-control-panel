package database

import (
	"context"
	_ "embed"
	"fmt"
	"sync"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/logger"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/000001_init_schema.sql
var schemaSQL string

var (
	activePool  *pgxpool.Pool
	poolLock    sync.RWMutex
	isConnected bool
)

// InitDatabase initializes the PostgreSQL connection pool and runs database schema migrations
func InitDatabase(ctx context.Context, cfg *config.Config) error {
	poolLock.Lock()
	defer poolLock.Unlock()

	if activePool != nil {
		activePool.Close()
		activePool = nil
	}

	isConnected = false

	// Step 1: Ensure target database exists
	if err := ensureDatabaseExists(ctx, cfg.DB); err != nil {
		logger.Warn("Database", fmt.Sprintf("Failed to auto-verify database existence: %v", err))
	}

	// Step 2: Connect to the target database
	poolConfig, err := pgxpool.ParseConfig(cfg.DB.ConnString())
	if err != nil {
		logger.Error("Database", "Failed to parse database connection string", err)
		return err
	}

	maxConns := cfg.DB.MaxConns
	if maxConns <= 0 {
		maxConns = 25
	}
	minConns := cfg.DB.MinConns
	if minConns < 0 {
		minConns = 5
	}
	if minConns > maxConns {
		minConns = maxConns
	}

	idleTime := time.Duration(cfg.DB.MaxConnIdleTime) * time.Second
	if idleTime <= 0 {
		idleTime = 10 * time.Minute
	}

	lifetime := time.Duration(cfg.DB.MaxConnLifetime) * time.Second
	if lifetime <= 0 {
		lifetime = 1 * time.Hour
	}

	poolConfig.MaxConns = int32(maxConns)
	poolConfig.MinConns = int32(minConns)
	poolConfig.MaxConnIdleTime = idleTime
	poolConfig.MaxConnLifetime = lifetime

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		logger.Error("Database", "Failed to initialize pgxpool", err)
		return err
	}

	// Step 3: Test connection with ping
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		logger.Warn("Database", fmt.Sprintf("PostgreSQL connection failed: %v. Running in Setup Mode.", err))
		return err
	}

	logger.Info("Database", fmt.Sprintf("Connected to PostgreSQL at %s:%d/%s", cfg.DB.Host, cfg.DB.Port, cfg.DB.Database))

	// Step 4: Execute database schema migrations
	if err := runMigrations(ctx, pool); err != nil {
		pool.Close()
		logger.Error("Database", "Schema migration failed", err)
		return err
	}
	activePool = pool
	isConnected = true

	logger.Info("Database", "Database schema and tables synchronized successfully.")
	return nil
}

// GetPool returns the active pgxpool instance
func GetPool() (*pgxpool.Pool, error) {
	poolLock.RLock()
	defer poolLock.RUnlock()

	if !isConnected || activePool == nil {
		return nil, fmt.Errorf("database is not connected")
	}
	return activePool, nil
}

// GetDB returns the active pgxpool instance (or nil if not connected)
func GetDB() *pgxpool.Pool {
	poolLock.RLock()
	defer poolLock.RUnlock()
	return activePool
}

// IsConnected returns whether the database connection is active
func IsConnected() bool {
	poolLock.RLock()
	defer poolLock.RUnlock()
	return isConnected
}

// ensureDatabaseExists tries connecting to the default 'postgres' db and creates the target DB if missing
func ensureDatabaseExists(ctx context.Context, dbCfg config.DBConfig) error {
	adminConn, err := pgx.Connect(ctx, dbCfg.AdminConnString())
	if err != nil {
		return err
	}
	defer adminConn.Close(ctx)

	var exists bool
	err = adminConn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)", dbCfg.Database).Scan(&exists)
	if err != nil {
		return err
	}

	if !exists {
		logger.Info("Database", fmt.Sprintf("Database '%s' does not exist. Creating automatically...", dbCfg.Database))
		// Note: CREATE DATABASE cannot run inside a transaction or prepared statement with parameters
		_, err = adminConn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbCfg.Database}.Sanitize())
		if err != nil {
			return fmt.Errorf("failed to create database: %w", err)
		}
		logger.Info("Database", fmt.Sprintf("Database '%s' created successfully!", dbCfg.Database))
	}

	return nil
}

func runMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	// Pre-migration upgrades: ensure existing tables receive new columns before schemaSQL seeds them
	preUpgradeSQL := `
		DO $$ 
		BEGIN 
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'system_roles') THEN 
				ALTER TABLE system_roles ADD COLUMN IF NOT EXISTS permissions JSONB DEFAULT '{}'::jsonb;
			END IF; 
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'users') THEN 
				ALTER TABLE users ADD COLUMN IF NOT EXISTS force_password_change BOOLEAN DEFAULT false;
				ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_enabled BOOLEAN DEFAULT false;
				ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_secret TEXT DEFAULT '';
				ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_last_step BIGINT DEFAULT 0;
		ALTER TABLE users ADD COLUMN IF NOT EXISTS email TEXT DEFAULT '';
		ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN DEFAULT false;

		CREATE TABLE IF NOT EXISTS email_tokens (
			id SERIAL PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			token VARCHAR(255) UNIQUE NOT NULL,
			expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
			used_at TIMESTAMP WITH TIME ZONE,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_email_tokens_user_id ON email_tokens(user_id);
				ALTER TABLE users ADD COLUMN IF NOT EXISTS email TEXT DEFAULT '';
				ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN DEFAULT false;
			END IF; 
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'remote_host_configs') THEN 
				ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
				ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS group_name VARCHAR(255) DEFAULT 'Default';
				ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS tags TEXT[] DEFAULT '{}';
			END IF; 
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'activity_logs') THEN 
				ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
				ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_enabled BOOLEAN DEFAULT false;
		ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_secret TEXT DEFAULT '';
		ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_last_step BIGINT DEFAULT 0;

		ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS ip_address VARCHAR(45) DEFAULT '';
			END IF; 
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'topology_pending') THEN 
				ALTER TABLE topology_pending ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
			END IF; 
			IF EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'topology_sheets') THEN 
				ALTER TABLE topology_sheets ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
				ALTER TABLE topology_sheets ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
			END IF; 
		END $$;
	`
	if _, err := pool.Exec(ctx, preUpgradeSQL); err != nil {
		return fmt.Errorf("pre-migration upgrade failed: %w", err)
	}

	if schemaSQL == "" {
		return fmt.Errorf("schema migration SQL is empty")
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		return fmt.Errorf("initial schema migration failed: %w", err)
	}

	// Dynamic incremental updates for existing databases
	upgradeSQL := `
		ALTER TABLE system_roles ADD COLUMN IF NOT EXISTS permissions JSONB DEFAULT '{}'::jsonb;
		INSERT INTO system_roles (name, description, is_default, permissions) VALUES 
			('ADMIN', 'Full system administrator with unrestricted access', true, '{"*": "manage"}'::jsonb),
			('OPERATOR', 'Operational user with read and manage access to monitoring, servers, and network', true, '{"dashboard": "manage", "remote_servers": "manage", "server_inventory": "manage", "infrastructure": "manage", "network_topology": "manage", "ipam": "manage", "backup": "manage", "connections": "manage", "security": "manage", "status_pages": "manage", "reports": "manage", "snmp": "manage", "opensearch": "manage", "grok_debugger": "manage", "dataprepper_config": "manage", "prometheus_config": "manage", "opentelemetry_config": "manage", "haproxy_config": "manage", "wireguard_vpn": "manage", "monitoring_instances": "manage", "slideshow": "manage", "settings": "manage"}'::jsonb),
			('VIEWER', 'Read-only observer access across all monitoring and telemetry views', true, '{"dashboard": "read", "remote_servers": "read", "server_inventory": "read", "infrastructure": "read", "network_topology": "read", "ipam": "read", "backup": "none", "connections": "read", "security": "none", "status_pages": "read", "reports": "read", "snmp": "read", "opensearch": "read", "grok_debugger": "read", "dataprepper_config": "read", "prometheus_config": "read", "opentelemetry_config": "read", "haproxy_config": "read", "wireguard_vpn": "read", "monitoring_instances": "read", "slideshow": "read", "settings": "none"}'::jsonb)
		ON CONFLICT (name) DO UPDATE SET 
			permissions = EXCLUDED.permissions,
			description = EXCLUDED.description;

		-- Update existing databases so VIEWER role does not grant backup or security access
		UPDATE system_roles 
		SET permissions = permissions || '{"backup": "none", "security": "none"}'::jsonb 
		WHERE name = 'VIEWER';

		ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS ip_address VARCHAR(45) DEFAULT '';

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

		CREATE TABLE IF NOT EXISTS haproxy_configs (
			host_id VARCHAR(50) PRIMARY KEY REFERENCES remote_host_configs(id) ON DELETE CASCADE,
			mode VARCHAR(10) NOT NULL DEFAULT 'form',
			config JSONB NOT NULL DEFAULT '{}'::jsonb,
			updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS wireguard_configs (
			host_id VARCHAR(50) PRIMARY KEY REFERENCES remote_host_configs(id) ON DELETE CASCADE,
			config JSONB NOT NULL DEFAULT '{}'::jsonb,
			updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		ALTER TABLE remote_host_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		CREATE INDEX IF NOT EXISTS idx_remote_host_configs_user_id ON remote_host_configs(user_id);

		UPDATE remote_host_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		INSERT INTO backup_destinations (id, name, dest_type, config, is_active)
		SELECT 'dest-local-default', 'Local Storage (Default)', 'local', '{"path": "/app/backups"}'::jsonb, true
		WHERE NOT EXISTS (SELECT 1 FROM backup_destinations WHERE id = 'dest-local-default' OR (dest_type = 'local' AND (config->>'path' = '/app/backups' OR config->>'path' = '/opt/backups')));

		ALTER TABLE backup_schedules ADD COLUMN IF NOT EXISTS db_config_ids TEXT[] DEFAULT '{}';
		ALTER TABLE backup_schedules ALTER COLUMN db_config_id DROP NOT NULL;
		ALTER TABLE backup_schedules ADD COLUMN IF NOT EXISTS schedule_type VARCHAR(20) DEFAULT 'database';
		ALTER TABLE backup_schedules ADD COLUMN IF NOT EXISTS docker_connection_id VARCHAR(50);
		ALTER TABLE backup_schedules ADD COLUMN IF NOT EXISTS container_ids TEXT[] DEFAULT '{}';
		ALTER TABLE backup_schedules ADD COLUMN IF NOT EXISTS stop_during_backup BOOLEAN DEFAULT false;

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
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS opentelemetry_config_history (
			id VARCHAR(50) PRIMARY KEY,
			otel_config_id VARCHAR(50) REFERENCES opentelemetry_configs(id) ON DELETE CASCADE,
			content TEXT NOT NULL,
			created_by VARCHAR(100),
			change_summary VARCHAR(255),
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		CREATE INDEX IF NOT EXISTS idx_otel_configs_ssh_host ON opentelemetry_configs(ssh_host);
		CREATE INDEX IF NOT EXISTS idx_otel_config_history_config_id ON opentelemetry_config_history(otel_config_id);

		CREATE TABLE IF NOT EXISTS otel_export_settings (
			id VARCHAR(20) PRIMARY KEY DEFAULT 'default',
			traces_config JSONB NOT NULL DEFAULT '{}'::jsonb,
			logs_config JSONB NOT NULL DEFAULT '{}'::jsonb,
			service_name VARCHAR(100) NOT NULL DEFAULT 'hephaestus-control-panel',
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);
		-- Split the single flat exporter config into independent traces/logs configs.
		ALTER TABLE otel_export_settings ADD COLUMN IF NOT EXISTS traces_config JSONB NOT NULL DEFAULT '{}'::jsonb;
		ALTER TABLE otel_export_settings ADD COLUMN IF NOT EXISTS logs_config JSONB NOT NULL DEFAULT '{}'::jsonb;
		ALTER TABLE otel_export_settings DROP COLUMN IF EXISTS traces_enabled;
		ALTER TABLE otel_export_settings DROP COLUMN IF EXISTS logs_enabled;
		ALTER TABLE otel_export_settings DROP COLUMN IF EXISTS endpoint;
		ALTER TABLE otel_export_settings DROP COLUMN IF EXISTS protocol;
		ALTER TABLE otel_export_settings DROP COLUMN IF EXISTS insecure;
		ALTER TABLE otel_export_settings DROP COLUMN IF EXISTS headers;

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

		CREATE TABLE IF NOT EXISTS vaultwarden_configs (
			id VARCHAR(50) PRIMARY KEY,
			name VARCHAR(255) NOT NULL DEFAULT 'Vaultwarden',
			server_url TEXT NOT NULL,
			email VARCHAR(255) NOT NULL,
			master_password_encrypted TEXT NOT NULL,
			is_active BOOLEAN DEFAULT true,
			last_synced_at TIMESTAMP WITH TIME ZONE,
			cached_ciphers JSONB DEFAULT '[]'::jsonb,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		UPDATE system_roles 
		SET permissions = permissions || '{"opentelemetry_config": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR') AND NOT (permissions ? 'opentelemetry_config');

		UPDATE system_roles 
		SET permissions = permissions || '{"opentelemetry_config": "read"}'::jsonb 
		WHERE name = 'VIEWER' AND NOT (permissions ? 'opentelemetry_config');

		UPDATE system_roles 
		SET permissions = permissions || '{"security": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR') AND NOT (permissions ? 'security');

		UPDATE system_roles 
		SET permissions = permissions || '{"security": "read"}'::jsonb 
		WHERE name = 'VIEWER' AND NOT (permissions ? 'security');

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
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		INSERT INTO docker_connections (id, name, host_type, socket_path, tcp_url, is_active, is_default)
		SELECT 'docker-local-default', 'Local Docker Host', 'local', '/var/run/docker.sock', '', true, true
		WHERE NOT EXISTS (SELECT 1 FROM docker_connections WHERE id = 'docker-local-default' OR is_default = true);

		UPDATE system_roles 
		SET permissions = permissions || '{"infrastructure": "manage", "connections": "manage", "reports": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR');

		UPDATE system_roles 
		SET permissions = permissions || '{"infrastructure": "read", "reports": "read", "connections": "read"}'::jsonb 
		WHERE name = 'VIEWER';

		CREATE TABLE IF NOT EXISTS docker_container_metadata (
			connection_id VARCHAR(50) NOT NULL,
			container_id VARCHAR(100) NOT NULL,
			container_name VARCHAR(255) NOT NULL,
			user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
			username VARCHAR(100),
			visibility VARCHAR(20) NOT NULL DEFAULT 'private',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY(connection_id, container_id)
		);
		ALTER TABLE docker_container_metadata ALTER COLUMN visibility SET DEFAULT 'private';
		UPDATE docker_container_metadata SET visibility = 'private' WHERE visibility = 'public' OR visibility IS NULL OR visibility = '';
		UPDATE docker_container_metadata SET username = 'administrator' WHERE username IS NULL OR username = '';
		CREATE INDEX IF NOT EXISTS idx_docker_container_meta_user ON docker_container_metadata(user_id);

		CREATE TABLE IF NOT EXISTS docker_container_shares (
			id VARCHAR(50) PRIMARY KEY,
			connection_id VARCHAR(50) NOT NULL,
			container_id VARCHAR(100) NOT NULL,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			permission VARCHAR(20) NOT NULL DEFAULT 'read',
			shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(connection_id, container_id, user_id)
		);
		CREATE INDEX IF NOT EXISTS idx_docker_container_shares_container ON docker_container_shares(connection_id, container_id);
		CREATE INDEX IF NOT EXISTS idx_docker_container_shares_user ON docker_container_shares(user_id);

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

		CREATE INDEX IF NOT EXISTS idx_visual_reports_user_id ON visual_reports(user_id);
		CREATE INDEX IF NOT EXISTS idx_visual_report_widgets_report_id ON visual_report_widgets(report_id);
		CREATE INDEX IF NOT EXISTS idx_visual_report_widgets_page ON visual_report_widgets(report_id, page_number);

		-- Status Pages (Halaman Status) upgrade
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

		CREATE TABLE IF NOT EXISTS status_page_groups (
			id VARCHAR(50) PRIMARY KEY,
			page_id VARCHAR(50) NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
			name VARCHAR(255) NOT NULL,
			sort_order INTEGER DEFAULT 0,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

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

		CREATE INDEX IF NOT EXISTS idx_status_pages_slug ON status_pages(slug);
		CREATE INDEX IF NOT EXISTS idx_status_pages_is_public ON status_pages(is_public);
		CREATE INDEX IF NOT EXISTS idx_status_page_groups_page_id ON status_page_groups(page_id);
		CREATE INDEX IF NOT EXISTS idx_status_page_items_page_id ON status_page_items(page_id);
		CREATE INDEX IF NOT EXISTS idx_status_page_items_group_id ON status_page_items(group_id);
		CREATE INDEX IF NOT EXISTS idx_status_page_incidents_page_id ON status_page_incidents(page_id);

		UPDATE system_roles 
		SET permissions = permissions || '{"status_pages": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR');

		UPDATE system_roles 
		SET permissions = permissions || '{"status_pages": "read"}'::jsonb 
		WHERE name = 'VIEWER';

		-- Topology Sheet Access & Granular Sharing
		ALTER TABLE topology_sheets ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE topology_sheets ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_topology_sheets_user_id ON topology_sheets(user_id);

		ALTER TABLE topology_sheets ALTER COLUMN visibility SET DEFAULT 'private';
		UPDATE topology_sheets SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE topology_sheets 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

		-- Restore visibility of existing sheets so they remain accessible across updates
		UPDATE topology_sheets SET visibility = 'public' WHERE id IN (1, 3, 4);

		-- Ensure source and destination labels exist for topology edges
		ALTER TABLE topology_edges ADD COLUMN IF NOT EXISTS source_label VARCHAR(100);
		ALTER TABLE topology_edges ADD COLUMN IF NOT EXISTS target_label VARCHAR(100);

		-- Topology Sheet-scoped Node Positions (Prevents position scrambling across sheets)
		CREATE TABLE IF NOT EXISTS topology_sheet_nodes (
			sheet_id INTEGER NOT NULL REFERENCES topology_sheets(id) ON DELETE CASCADE,
			device_id VARCHAR(50) NOT NULL REFERENCES topology_devices(id) ON DELETE CASCADE,
			x DOUBLE PRECISION NOT NULL,
			y DOUBLE PRECISION NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (sheet_id, device_id)
		);
		CREATE INDEX IF NOT EXISTS idx_topology_sheet_nodes_sheet ON topology_sheet_nodes(sheet_id);
		CREATE INDEX IF NOT EXISTS idx_topology_sheet_nodes_dev ON topology_sheet_nodes(device_id);

		-- Seed existing device positions per sheet from topology_devices
		INSERT INTO topology_sheet_nodes (sheet_id, device_id, x, y)
		SELECT sheet_id, id, COALESCE(x, 220), COALESCE(y, 130)
		FROM topology_devices
		WHERE sheet_id IS NOT NULL AND x IS NOT NULL AND y IS NOT NULL
		ON CONFLICT (sheet_id, device_id) DO NOTHING;

		-- Also seed device positions for devices connected by edges in any sheet
		INSERT INTO topology_sheet_nodes (sheet_id, device_id, x, y)
		SELECT DISTINCT e.sheet_id, d.id, COALESCE(d.x, 220), COALESCE(d.y, 130)
		FROM topology_edges e
		JOIN topology_devices d ON (d.id = e.source_id OR d.id = e.target_id)
		WHERE e.sheet_id IS NOT NULL AND d.x IS NOT NULL AND d.y IS NOT NULL
		ON CONFLICT (sheet_id, device_id) DO NOTHING;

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

		-- =========================================================================
		-- Multi-Tenant Connections & Granular Sharing Upgrades
		-- =========================================================================

		-- 1. Vaultwarden
		ALTER TABLE vaultwarden_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE vaultwarden_configs ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		ALTER TABLE vaultwarden_configs ADD COLUMN IF NOT EXISTS cached_folders JSONB DEFAULT '[]'::jsonb;
		CREATE INDEX IF NOT EXISTS idx_vaultwarden_configs_user_id ON vaultwarden_configs(user_id);
		UPDATE vaultwarden_configs SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE vaultwarden_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		-- 2. OpenSearch
		ALTER TABLE opensearch_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE opensearch_configs ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_opensearch_configs_user_id ON opensearch_configs(user_id);
		UPDATE opensearch_configs SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE opensearch_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		-- 3. Data Prepper
		ALTER TABLE dataprepper_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE dataprepper_configs ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_dataprepper_configs_user_id ON dataprepper_configs(user_id);
		UPDATE dataprepper_configs SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE dataprepper_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		-- 4. OpenTelemetry
		ALTER TABLE opentelemetry_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE opentelemetry_configs ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_opentelemetry_configs_user_id ON opentelemetry_configs(user_id);
		UPDATE opentelemetry_configs SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE opentelemetry_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		-- 5. Prometheus
		ALTER TABLE prometheus_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE prometheus_configs ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_prometheus_configs_user_id ON prometheus_configs(user_id);
		UPDATE prometheus_configs SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE prometheus_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		-- 6. Grafana
		ALTER TABLE grafana_configs ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE grafana_configs ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_grafana_configs_user_id ON grafana_configs(user_id);
		UPDATE grafana_configs SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE grafana_configs 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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
		CREATE INDEX IF NOT EXISTS idx_zabbix_shares_config_id ON zabbix_shares(config_id);
		CREATE INDEX IF NOT EXISTS idx_zabbix_shares_user_id ON zabbix_shares(user_id);

		-- 7. Docker Engine Connections
		ALTER TABLE docker_connections ADD COLUMN IF NOT EXISTS user_id INTEGER REFERENCES users(id) ON DELETE SET NULL;
		ALTER TABLE docker_connections ADD COLUMN IF NOT EXISTS visibility VARCHAR(20) NOT NULL DEFAULT 'private';
		CREATE INDEX IF NOT EXISTS idx_docker_connections_user_id ON docker_connections(user_id);
		UPDATE docker_connections SET visibility = 'private' WHERE visibility IS NULL OR visibility = '';
		UPDATE docker_connections 
		SET user_id = (SELECT id FROM users WHERE role = 'ADMIN' ORDER BY id ASC LIMIT 1)
		WHERE user_id IS NULL AND EXISTS (SELECT 1 FROM users WHERE role = 'ADMIN');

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

		-- =========================================================================
		-- Monitoring Instances & Granular Sharing
		-- =========================================================================
		CREATE TABLE IF NOT EXISTS monitoring_instances (
			id VARCHAR(50) PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			host VARCHAR(255) NOT NULL,
			ip_address VARCHAR(100),
			port INTEGER DEFAULT 8889,
			instance_type VARCHAR(50) DEFAULT 'server',
			group_name VARCHAR(100) DEFAULT 'Default',
			tags TEXT[] DEFAULT '{}',
			prometheus_target VARCHAR(255),
			remote_host_id VARCHAR(50) REFERENCES remote_host_configs(id) ON DELETE SET NULL,
			user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
			visibility VARCHAR(20) NOT NULL DEFAULT 'private',
			alert_enabled BOOLEAN DEFAULT true,
			notes TEXT,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		CREATE INDEX IF NOT EXISTS idx_monitoring_instances_user_id ON monitoring_instances(user_id);
		CREATE INDEX IF NOT EXISTS idx_monitoring_instances_group ON monitoring_instances(group_name);
		CREATE INDEX IF NOT EXISTS idx_monitoring_instances_remote_host ON monitoring_instances(remote_host_id);

		-- Ensure monitoring_instances visibility defaults to private and existing public instances are converted to private
		ALTER TABLE monitoring_instances ALTER COLUMN visibility SET DEFAULT 'private';
		UPDATE monitoring_instances SET visibility = 'private' WHERE visibility = 'public';

		-- Add metric source and last metrics cache columns
		ALTER TABLE monitoring_instances ADD COLUMN IF NOT EXISTS metric_source VARCHAR(20) DEFAULT 'ssh';
		ALTER TABLE monitoring_instances ALTER COLUMN metric_source SET DEFAULT 'ssh';
		ALTER TABLE monitoring_instances ADD COLUMN IF NOT EXISTS last_metrics JSONB;
		ALTER TABLE monitoring_instances ADD COLUMN IF NOT EXISTS last_metrics_at TIMESTAMP WITH TIME ZONE;

		-- 1. Auto-link unlinked monitoring_instances to remote_host_configs by host/IP or name matching (preserves existing metric_source)
		UPDATE monitoring_instances m
		SET remote_host_id = r.id
		FROM remote_host_configs r
		WHERE (m.remote_host_id IS NULL OR m.remote_host_id = '')
		  AND (m.host = r.host OR m.ip_address = r.host OR m.name = r.name);

		-- 2. Remove orphaned duplicate instances: if an instance is linked to remote_host_configs, delete any older unlinked duplicate with the same host/IP
		DELETE FROM monitoring_instances m_old
		USING monitoring_instances m_new
		WHERE m_old.id != m_new.id
		  AND (m_old.host = m_new.host OR m_old.ip_address = m_new.host)
		  AND (m_old.remote_host_id IS NULL OR m_old.remote_host_id = '')
		  AND (m_new.remote_host_id IS NOT NULL AND m_new.remote_host_id != '');

		-- 3. If there are duplicate instances linked to the exact same remote_host_id, keep the newest one and remove duplicates
		DELETE FROM monitoring_instances a
		USING monitoring_instances b
		WHERE a.id < b.id
		  AND a.remote_host_id = b.remote_host_id
		  AND a.remote_host_id IS NOT NULL AND a.remote_host_id != '';

		-- 4. Default fallback only for unconfigured/null metric_source (preserves user settings across updates)
		UPDATE monitoring_instances SET metric_source = 'prometheus' WHERE (metric_source IS NULL OR metric_source = '' OR metric_source = 'auto') AND (port = 8889 OR port = 9100 OR (prometheus_target IS NOT NULL AND prometheus_target != ''));
		UPDATE monitoring_instances SET metric_source = 'ssh' WHERE metric_source IS NULL OR metric_source = '' OR metric_source = 'auto';

		-- Metrics history table for lightweight persistence & trend graphs
		CREATE TABLE IF NOT EXISTS instance_metrics_history (
			id BIGSERIAL PRIMARY KEY,
			instance_id VARCHAR(50) NOT NULL REFERENCES monitoring_instances(id) ON DELETE CASCADE,
			cpu_pct REAL,
			mem_pct REAL,
			disk_pct REAL,
			net_total_mb REAL,
			net_rx_mb REAL,
			net_tx_mb REAL,
			source VARCHAR(20) DEFAULT 'ssh',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);
		ALTER TABLE instance_metrics_history ADD COLUMN IF NOT EXISTS net_rx_mb REAL;
		ALTER TABLE instance_metrics_history ADD COLUMN IF NOT EXISTS net_tx_mb REAL;
		CREATE INDEX IF NOT EXISTS idx_inst_metrics_hist_time ON instance_metrics_history (instance_id, created_at DESC);

		CREATE TABLE IF NOT EXISTS monitoring_instance_shares (
			id VARCHAR(50) PRIMARY KEY,
			instance_id VARCHAR(50) NOT NULL REFERENCES monitoring_instances(id) ON DELETE CASCADE,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			permission VARCHAR(20) NOT NULL DEFAULT 'read',
			shared_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(instance_id, user_id)
		);

		CREATE INDEX IF NOT EXISTS idx_monitoring_instance_shares_inst ON monitoring_instance_shares(instance_id);
		CREATE INDEX IF NOT EXISTS idx_monitoring_instance_shares_user ON monitoring_instance_shares(user_id);

		UPDATE system_roles 
		SET permissions = permissions || '{"monitoring_instances": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR');

		UPDATE system_roles 
		SET permissions = permissions || '{"monitoring_instances": "read"}'::jsonb 
		WHERE name = 'VIEWER';

		-- =========================================================================
		-- IP Address Management (IPAM) Tables & Scan Engine
		-- =========================================================================
		CREATE TABLE IF NOT EXISTS ipam_subnets (
			id VARCHAR(50) PRIMARY KEY,
			name VARCHAR(150) NOT NULL,
			cidr VARCHAR(100) NOT NULL UNIQUE,
			ip_version VARCHAR(10) DEFAULT 'ipv4',
			gateway VARCHAR(100) DEFAULT '',
			vlan_id INTEGER DEFAULT 0,
			vrf VARCHAR(50) DEFAULT 'Default',
			description TEXT DEFAULT '',
			scan_interval VARCHAR(20) DEFAULT '6h',
			last_scanned_at TIMESTAMP WITH TIME ZONE,
			next_scan_at TIMESTAMP WITH TIME ZONE,
			total_ips INTEGER DEFAULT 0,
			total_used_ips INTEGER DEFAULT 0,
			total_unused_ips INTEGER DEFAULT 0,
			user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		CREATE INDEX IF NOT EXISTS idx_ipam_subnets_cidr ON ipam_subnets(cidr);
		CREATE INDEX IF NOT EXISTS idx_ipam_subnets_user_id ON ipam_subnets(user_id);

		CREATE TABLE IF NOT EXISTS ipam_addresses (
			id VARCHAR(50) PRIMARY KEY,
			subnet_id VARCHAR(50) NOT NULL REFERENCES ipam_subnets(id) ON DELETE CASCADE,
			ip_address VARCHAR(100) NOT NULL,
			ip_version VARCHAR(10) DEFAULT 'ipv4',
			status VARCHAR(20) NOT NULL DEFAULT 'active',
			hostname VARCHAR(150) DEFAULT '',
			mac_address VARCHAR(50) DEFAULT '',
			mac_vendor VARCHAR(100) DEFAULT '',
			os_family VARCHAR(50) DEFAULT 'Unknown',
			device_type VARCHAR(50) DEFAULT 'Server',
			is_online BOOLEAN DEFAULT false,
			response_time_ms INTEGER DEFAULT 0,
			last_seen_at TIMESTAMP WITH TIME ZONE,
			notes TEXT DEFAULT '',
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(subnet_id, ip_address)
		);

		CREATE INDEX IF NOT EXISTS idx_ipam_addresses_subnet_id ON ipam_addresses(subnet_id);
		CREATE INDEX IF NOT EXISTS idx_ipam_addresses_ip ON ipam_addresses(ip_address);
		CREATE INDEX IF NOT EXISTS idx_ipam_addresses_status ON ipam_addresses(status);

		-- Incremental upgrades for IPAM
		ALTER TABLE ipam_subnets ADD COLUMN IF NOT EXISTS ip_version VARCHAR(10) DEFAULT 'ipv4';
		ALTER TABLE ipam_subnets ALTER COLUMN cidr TYPE VARCHAR(100);
		ALTER TABLE ipam_subnets ALTER COLUMN gateway TYPE VARCHAR(100);

		ALTER TABLE ipam_addresses ADD COLUMN IF NOT EXISTS ip_version VARCHAR(10) DEFAULT 'ipv4';
		ALTER TABLE ipam_addresses ADD COLUMN IF NOT EXISTS os_family VARCHAR(50) DEFAULT 'Unknown';
		ALTER TABLE ipam_addresses ADD COLUMN IF NOT EXISTS mac_vendor VARCHAR(100) DEFAULT '';
		ALTER TABLE ipam_addresses ALTER COLUMN ip_address TYPE VARCHAR(100);

		UPDATE ipam_addresses SET status = 'active' WHERE status = 'discovered' OR (is_online = true AND status = 'offline');
		UPDATE ipam_addresses SET status = 'offline' WHERE status = 'active' AND is_online = false;
		UPDATE ipam_addresses SET os_family = 'Linux' WHERE (os_family IS NULL OR os_family = '' OR os_family = 'Unknown') AND is_online = true;

		CREATE TABLE IF NOT EXISTS ipam_scan_logs (
			id VARCHAR(50) PRIMARY KEY,
			subnet_id VARCHAR(50) NOT NULL REFERENCES ipam_subnets(id) ON DELETE CASCADE,
			started_at TIMESTAMP WITH TIME ZONE NOT NULL,
			finished_at TIMESTAMP WITH TIME ZONE NOT NULL,
			duration_ms INTEGER NOT NULL,
			scanned_ips INTEGER NOT NULL,
			found_active INTEGER NOT NULL,
			status VARCHAR(20) NOT NULL DEFAULT 'success',
			error_message TEXT DEFAULT ''
		);

		CREATE INDEX IF NOT EXISTS idx_ipam_scan_logs_subnet ON ipam_scan_logs(subnet_id);
		CREATE INDEX IF NOT EXISTS idx_ipam_scan_logs_started ON ipam_scan_logs(started_at DESC);

		UPDATE system_roles 
		SET permissions = permissions || '{"ipam": "manage", "monitoring_instances": "manage", "slideshow": "manage", "infrastructure": "manage", "status_pages": "manage", "reports": "manage", "security": "manage", "server_inventory": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR');

		UPDATE system_roles 
		SET permissions = permissions || '{"ipam": "read", "monitoring_instances": "read", "slideshow": "read", "infrastructure": "read", "status_pages": "read", "reports": "read", "server_inventory": "read"}'::jsonb 
		WHERE name = 'VIEWER';

		-- =========================================================================
		-- Server Inventory Specification & Hardware Table
		-- =========================================================================
		CREATE TABLE IF NOT EXISTS server_inventory (
			id VARCHAR(50) PRIMARY KEY,
			remote_host_id VARCHAR(50) REFERENCES remote_host_configs(id) ON DELETE SET NULL,
			server_name TEXT NOT NULL,
			ip_address TEXT NOT NULL,
			os_version TEXT DEFAULT 'N/A',
			os_type TEXT DEFAULT 'Linux',
			architecture_type TEXT DEFAULT 'N/A',
			processor_model TEXT DEFAULT 'N/A',
			total_core TEXT DEFAULT 'N/A',
			total_memory TEXT DEFAULT 'N/A',
			total_dimm_memory TEXT DEFAULT 'N/A',
			total_storage_size TEXT DEFAULT 'N/A',
			total_disk_count TEXT DEFAULT 'N/A',
			total_network_interfaces TEXT DEFAULT 'N/A',
			gpu_model TEXT DEFAULT 'N/A',
			gpu_type TEXT DEFAULT 'N/A',
			total_vram TEXT DEFAULT 'N/A',
			status TEXT DEFAULT 'active',
			notes TEXT DEFAULT '',
			user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
			last_synced_at TIMESTAMP WITH TIME ZONE,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);

		-- Incremental upgrades for server_inventory
		ALTER TABLE server_inventory ALTER COLUMN server_name TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN ip_address TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN os_version TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN os_type TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN architecture_type TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN processor_model TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_core TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_memory TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_dimm_memory TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_storage_size TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_disk_count TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_network_interfaces TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN gpu_model TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN gpu_type TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN total_vram TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN status TYPE TEXT;
		ALTER TABLE server_inventory ALTER COLUMN notes TYPE TEXT;

		CREATE INDEX IF NOT EXISTS idx_server_inventory_remote_host ON server_inventory(remote_host_id);
		CREATE INDEX IF NOT EXISTS idx_server_inventory_ip ON server_inventory(ip_address);
		CREATE INDEX IF NOT EXISTS idx_server_inventory_user_id ON server_inventory(user_id);
		CREATE INDEX IF NOT EXISTS idx_server_inventory_server_name ON server_inventory(server_name);

		-- =========================================================================
		-- System Events & Operational Incidents Center
		-- =========================================================================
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

		UPDATE system_roles 
		SET permissions = permissions || '{"events": "manage"}'::jsonb 
		WHERE name IN ('ADMIN', 'OPERATOR');

		UPDATE system_roles 
		SET permissions = permissions || '{"events": "read"}'::jsonb 
		WHERE name = 'VIEWER';

		-- Sanitize any formatted pointer string in legacy event messages
		UPDATE system_events 
		SET message = 'Database/Container backup failed: operation encountered an error.' 
		WHERE message LIKE '%!s(%' OR message LIKE '%0x%';
	`
	if _, err := pool.Exec(ctx, upgradeSQL); err != nil {
		logger.Warn("Database", fmt.Sprintf("Incremental upgrades execution notice: %v", err))
	}

	return nil
}
