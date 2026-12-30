package database

import (
	"context"
	"embed"
	_ "embed"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/logger"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/000001_init_schema.sql
var schemaSQL string

//go:embed migrations/upgrade_*.sql
var upgradeFS embed.FS

// applyUpgradeSQL applies every migrations/upgrade_NNNNNN_*.sql file that this
// database has not recorded yet, in filename order. Numbered files replace the
// single grow-only upgrade.sql: contributors add a new file instead of editing
// a shared one, so two pull requests cannot conflict on the same lines.
//
// Rules for new files: the next free number, statements must be idempotent, and
// never edit a file that has shipped.
func applyUpgradeSQL(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	names, err := fs.Glob(upgradeFS, "migrations/upgrade_*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	for _, name := range names {
		version, err := migrationVersion(name)
		if err != nil {
			return err
		}

		var applied bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}

		body, err := upgradeFS.ReadFile(name)
		if err != nil {
			return err
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration %s failed: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	return nil
}

// migrationVersion reads NNNNNN from migrations/upgrade_NNNNNN_<name>.sql.
func migrationVersion(name string) (int, error) {
	base := strings.TrimSuffix(strings.TrimPrefix(name, "migrations/upgrade_"), ".sql")
	prefix, _, ok := strings.Cut(base, "_")
	if !ok {
		return 0, fmt.Errorf("migration %q must be named upgrade_NNNNNN_description.sql", name)
	}
	version, err := strconv.Atoi(prefix)
	if err != nil {
		return 0, fmt.Errorf("migration %q has a non-numeric version: %w", name, err)
	}
	return version, nil
}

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

	// Incremental updates for existing databases: one numbered file per change,
	// applied once and recorded in schema_migrations (see applyUpgradeSQL).
	if err := applyUpgradeSQL(ctx, pool); err != nil {
		logger.Warn("Database", fmt.Sprintf("Incremental upgrades execution notice: %v", err))
	}

	return nil
}
