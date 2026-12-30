package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"

	"github.com/jackc/pgx/v5"
)

type BackupRepository struct{}

var destinationSecretFields = []string{"secretAccessKey", "password", "sshKey"}

// Preserve masked ciphertext verbatim. Re-encrypting it would silently double
// encrypt credentials whenever an operator edits an unrelated destination field.
func encryptDestinationSecrets(next, stored map[string]interface{}) error {
	for _, field := range destinationSecretFields {
		value, _ := next[field].(string)
		if value == "" || value == "********" {
			if old, exists := stored[field]; exists {
				next[field] = old
			} else {
				delete(next, field)
			}
			continue
		}
		encrypted, err := config.EncryptText(value)
		if err != nil {
			return fmt.Errorf("encrypt destination %s: %w", field, err)
		}
		next[field] = encrypted
	}
	return nil
}

func NewBackupRepository() *BackupRepository {
	return &BackupRepository{}
}

// Database Configs
func (r *BackupRepository) ListDBConfigs(ctx context.Context) ([]domain.BackupDbConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, name, db_type, host, port, username, database_name, ssh_host, ssh_port, ssh_user, ssh_auth, created_at FROM backup_database_configs ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.BackupDbConfig
	for rows.Next() {
		var c domain.BackupDbConfig
		if err := rows.Scan(&c.ID, &c.Name, &c.DBType, &c.Host, &c.Port, &c.Username, &c.DatabaseName, &c.SSHHost, &c.SSHPort, &c.SSHUser, &c.SSHAuth, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Password = "********"
		list = append(list, c)
	}
	return list, nil
}

func (r *BackupRepository) GetRawDBConfig(ctx context.Context, id string) (*domain.BackupDbConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	var c domain.BackupDbConfig
	err = pool.QueryRow(ctx, `SELECT id, name, db_type, host, port, username, password, database_name, ssh_host, ssh_port, ssh_user, ssh_auth, ssh_password, ssh_key, created_at FROM backup_database_configs WHERE id = $1`, id).
		Scan(&c.ID, &c.Name, &c.DBType, &c.Host, &c.Port, &c.Username, &c.Password, &c.DatabaseName, &c.SSHHost, &c.SSHPort, &c.SSHUser, &c.SSHAuth, &c.SSHPassword, &c.SSHKey, &c.CreatedAt)
	if err != nil {
		return nil, err
	}

	if dec, err := config.DecryptText(c.Password); err == nil {
		c.Password = dec
	}
	if c.SSHPassword != nil && *c.SSHPassword != "" {
		if dec, err := config.DecryptText(*c.SSHPassword); err == nil {
			c.SSHPassword = &dec
		}
	}
	if c.SSHKey != nil && *c.SSHKey != "" {
		if dec, err := config.DecryptText(*c.SSHKey); err == nil {
			c.SSHKey = &dec
		}
	}
	return &c, nil
}

func (r *BackupRepository) SaveDBConfig(ctx context.Context, c domain.BackupDbConfig) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	encPassword := c.Password
	if c.Password != "" && c.Password != "********" {
		enc, err := config.EncryptText(c.Password)
		if err != nil {
			return fmt.Errorf("cannot encrypt backup database password: %w", err)
		}
		encPassword = enc
	}

	var encSSHPassword, encSSHKey *string
	if c.SSHPassword != nil && *c.SSHPassword != "" && *c.SSHPassword != "********" {
		enc, err := config.EncryptText(*c.SSHPassword)
		if err != nil {
			return fmt.Errorf("cannot encrypt backup SSH password: %w", err)
		}
		encSSHPassword = &enc
	}
	if c.SSHKey != nil && *c.SSHKey != "" && *c.SSHKey != "********" {
		enc, err := config.EncryptText(*c.SSHKey)
		if err != nil {
			return fmt.Errorf("cannot encrypt backup SSH key: %w", err)
		}
		encSSHKey = &enc
	}

	query := `INSERT INTO backup_database_configs (id, name, db_type, host, port, username, password, database_name, ssh_host, ssh_port, ssh_user, ssh_auth, ssh_password, ssh_key)
              VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
              ON CONFLICT (id) DO UPDATE SET
                name = EXCLUDED.name, db_type = EXCLUDED.db_type, host = EXCLUDED.host, port = EXCLUDED.port,
                username = EXCLUDED.username,
                password = CASE WHEN $7 = '********' OR $7 = '' THEN backup_database_configs.password ELSE $7 END,
                database_name = EXCLUDED.database_name, ssh_host = EXCLUDED.ssh_host, ssh_port = EXCLUDED.ssh_port,
                ssh_user = EXCLUDED.ssh_user, ssh_auth = EXCLUDED.ssh_auth,
                ssh_password = CASE WHEN $13 IS NULL OR $13 = '********' OR $13 = '' THEN backup_database_configs.ssh_password ELSE $13 END,
                ssh_key = CASE WHEN $14 IS NULL OR $14 = '********' OR $14 = '' THEN backup_database_configs.ssh_key ELSE $14 END`

	_, err = pool.Exec(ctx, query, c.ID, c.Name, c.DBType, c.Host, c.Port, c.Username, encPassword, c.DatabaseName, c.SSHHost, c.SSHPort, c.SSHUser, c.SSHAuth, encSSHPassword, encSSHKey)
	return err
}

func (r *BackupRepository) DeleteDBConfig(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM backup_database_configs WHERE id = $1`, id)
	return err
}

// Destinations
func (r *BackupRepository) ListDestinations(ctx context.Context) ([]domain.BackupDestination, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, name, dest_type, config, is_active, created_at FROM backup_destinations ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.BackupDestination
	for rows.Next() {
		var d domain.BackupDestination
		var cfgRaw []byte
		if err := rows.Scan(&d.ID, &d.Name, &d.DestType, &cfgRaw, &d.IsActive, &d.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cfgRaw, &d.Config)
		// Mask secrets in response
		if _, ok := d.Config["secretAccessKey"]; ok {
			d.Config["secretAccessKey"] = "********"
		}
		if _, ok := d.Config["password"]; ok {
			d.Config["password"] = "********"
		}
		if _, ok := d.Config["sshKey"]; ok {
			d.Config["sshKey"] = "********"
		}
		list = append(list, d)
	}
	return list, nil
}

func (r *BackupRepository) GetRawDestination(ctx context.Context, id string) (*domain.BackupDestination, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	var d domain.BackupDestination
	var cfgRaw []byte
	err = pool.QueryRow(ctx, `SELECT id, name, dest_type, config, is_active, created_at FROM backup_destinations WHERE id = $1`, id).
		Scan(&d.ID, &d.Name, &d.DestType, &cfgRaw, &d.IsActive, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(cfgRaw, &d.Config)

	for _, field := range destinationSecretFields {
		if value, ok := d.Config[field].(string); ok && value != "" {
			plain, err := config.DecryptText(value)
			if err != nil {
				return nil, fmt.Errorf("decrypt destination %s: %w", field, err)
			}
			d.Config[field] = plain
		}
	}

	return &d, nil
}

func (r *BackupRepository) SaveDestination(ctx context.Context, d domain.BackupDestination) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	safeConfig := make(map[string]interface{})
	for k, v := range d.Config {
		safeConfig[k] = v
	}

	var oldConfig map[string]interface{}
	if d.ID != "" {
		var raw []byte
		err := pool.QueryRow(ctx, `SELECT config FROM backup_destinations WHERE id=$1`, d.ID).Scan(&raw)
		if err == nil {
			if err := json.Unmarshal(raw, &oldConfig); err != nil {
				return err
			}
		} else if err != pgx.ErrNoRows {
			return err
		}
	}
	if err := encryptDestinationSecrets(safeConfig, oldConfig); err != nil {
		return err
	}

	cfgJSON, err := json.Marshal(safeConfig)
	if err != nil {
		return err
	}
	query := `INSERT INTO backup_destinations (id, name, dest_type, config, is_active)
              VALUES ($1, $2, $3, $4, $5)
              ON CONFLICT (id) DO UPDATE SET
                name = EXCLUDED.name, dest_type = EXCLUDED.dest_type, config = EXCLUDED.config, is_active = EXCLUDED.is_active`
	_, err = pool.Exec(ctx, query, d.ID, d.Name, d.DestType, cfgJSON, d.IsActive)
	return err
}

func (r *BackupRepository) DeleteDestination(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM backup_destinations WHERE id = $1`, id)
	return err
}

// Schedules
func (r *BackupRepository) ListSchedules(ctx context.Context) ([]domain.BackupSchedule, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, name, COALESCE(schedule_type, 'database'), COALESCE(db_config_id, ''), COALESCE(db_config_ids, '{}'), COALESCE(docker_connection_id, ''), COALESCE(container_ids, '{}'), COALESCE(stop_during_backup, false), destination_id, cron_expression, is_active, last_run, next_run, created_at FROM backup_schedules ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.BackupSchedule
	for rows.Next() {
		var s domain.BackupSchedule
		if err := rows.Scan(&s.ID, &s.Name, &s.ScheduleType, &s.DBConfigID, &s.DBConfigIDs, &s.DockerConnectionID, &s.ContainerIDs, &s.StopDuringBackup, &s.DestinationID, &s.CronExpression, &s.IsActive, &s.LastRun, &s.NextRun, &s.CreatedAt); err != nil {
			return nil, err
		}
		if s.ScheduleType == "" {
			s.ScheduleType = "database"
		}
		if len(s.DBConfigIDs) == 0 && s.DBConfigID != "" {
			s.DBConfigIDs = []string{s.DBConfigID}
		}
		list = append(list, s)
	}
	return list, nil
}

func (r *BackupRepository) SaveSchedule(ctx context.Context, s domain.BackupSchedule) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	if s.ScheduleType == "" {
		s.ScheduleType = "database"
	}

	if s.ScheduleType == "database" {
		if len(s.DBConfigIDs) > 0 {
			if s.DBConfigID == "" || s.DBConfigIDs[0] != "*" {
				s.DBConfigID = s.DBConfigIDs[0]
			}
		} else if s.DBConfigID != "" {
			s.DBConfigIDs = []string{s.DBConfigID}
		}
	}

	var dbConfigIDParam *string
	if s.DBConfigID != "" && s.DBConfigID != "*" {
		dbConfigIDParam = &s.DBConfigID
	}

	query := `INSERT INTO backup_schedules (id, name, schedule_type, db_config_id, db_config_ids, docker_connection_id, container_ids, stop_during_backup, destination_id, cron_expression, is_active)
              VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
              ON CONFLICT (id) DO UPDATE SET
                name = EXCLUDED.name, schedule_type = EXCLUDED.schedule_type,
                db_config_id = EXCLUDED.db_config_id, db_config_ids = EXCLUDED.db_config_ids,
                docker_connection_id = EXCLUDED.docker_connection_id, container_ids = EXCLUDED.container_ids,
                stop_during_backup = EXCLUDED.stop_during_backup,
                destination_id = EXCLUDED.destination_id, cron_expression = EXCLUDED.cron_expression, is_active = EXCLUDED.is_active`
	_, err = pool.Exec(ctx, query, s.ID, s.Name, s.ScheduleType, dbConfigIDParam, s.DBConfigIDs, s.DockerConnectionID, s.ContainerIDs, s.StopDuringBackup, s.DestinationID, s.CronExpression, s.IsActive)
	return err
}

func (r *BackupRepository) UpdateScheduleRuns(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE backup_schedules SET last_run = NOW() WHERE id = $1`, id)
	return err
}

func (r *BackupRepository) DeleteSchedule(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM backup_schedules WHERE id = $1`, id)
	return err
}

// History
func (r *BackupRepository) ListHistory(ctx context.Context, limit, offset int) ([]domain.BackupHistoryEntry, int, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, 0, err
	}
	var count int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM backup_history`).Scan(&count)

	rows, err := pool.Query(ctx, `SELECT id, db_config_id, destination_id, db_name, db_type, dest_type, filename, file_size, status, error_message, started_at, completed_at FROM backup_history ORDER BY started_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []domain.BackupHistoryEntry
	for rows.Next() {
		var h domain.BackupHistoryEntry
		if err := rows.Scan(&h.ID, &h.DBConfigID, &h.DestinationID, &h.DBName, &h.DBType, &h.DestType, &h.Filename, &h.FileSize, &h.Status, &h.ErrorMessage, &h.StartedAt, &h.CompletedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, h)
	}
	return list, count, nil
}

func (r *BackupRepository) CreateHistory(ctx context.Context, h domain.BackupHistoryEntry) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	query := `INSERT INTO backup_history (id, db_config_id, destination_id, db_name, db_type, dest_type, filename, file_size, status, started_at)
              VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'running', NOW())`
	_, err = pool.Exec(ctx, query, h.ID, h.DBConfigID, h.DestinationID, h.DBName, h.DBType, h.DestType, h.Filename, h.FileSize)
	return err
}

func (r *BackupRepository) UpdateHistoryStatus(ctx context.Context, id, status string, fileSize int64, errMsg *string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	query := `UPDATE backup_history SET status = $1, file_size = $2, error_message = $3, completed_at = NOW() WHERE id = $4`
	_, err = pool.Exec(ctx, query, status, fileSize, errMsg, id)
	return err
}

func (r *BackupRepository) GetHistoryEntry(ctx context.Context, id string) (*domain.BackupHistoryEntry, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	var h domain.BackupHistoryEntry
	err = pool.QueryRow(ctx, `SELECT id, db_config_id, destination_id, db_name, db_type, dest_type, filename, file_size, status, error_message, started_at, completed_at FROM backup_history WHERE id = $1`, id).
		Scan(&h.ID, &h.DBConfigID, &h.DestinationID, &h.DBName, &h.DBType, &h.DestType, &h.Filename, &h.FileSize, &h.Status, &h.ErrorMessage, &h.StartedAt, &h.CompletedAt)
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (r *BackupRepository) DeleteHistory(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM backup_history WHERE id = $1`, id)
	return err
}
