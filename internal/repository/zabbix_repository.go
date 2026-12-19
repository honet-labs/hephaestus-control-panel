package repository

import (
	"context"
	"fmt"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
)

// ZabbixRepository stores Zabbix API connections (read-only monitoring source)
type ZabbixRepository struct{}

func NewZabbixRepository() *ZabbixRepository {
	return &ZabbixRepository{}
}

func (r *ZabbixRepository) List(ctx context.Context, userID int, userRole string) ([]domain.ZabbixConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	if domain.IsAdminRole(userRole) {
		rows, err := pool.Query(ctx, `
			SELECT c.id, c.name, c.host, c.api_token, c.is_active, c.created_at,
			       c.user_id, COALESCE(u.username, 'Admin'), COALESCE(c.visibility, 'private'),
			       (SELECT COUNT(*) FROM zabbix_shares WHERE config_id = c.id)
			FROM zabbix_configs c
			LEFT JOIN users u ON c.user_id = u.id
			ORDER BY c.name ASC`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var list []domain.ZabbixConfig
		for rows.Next() {
			var c domain.ZabbixConfig
			if err := rows.Scan(&c.ID, &c.Name, &c.Host, &c.APIToken, &c.IsActive, &c.CreatedAt,
				&c.UserID, &c.OwnerUsername, &c.Visibility, &c.SharesCount); err != nil {
				return nil, err
			}
			c.IsOwner = true
			c.UserPermission = "manage"
			list = append(list, c)
		}
		return list, rows.Err()
	}

	rows, err := pool.Query(ctx, `
		SELECT c.id, c.name, c.host, c.api_token, c.is_active, c.created_at,
		       c.user_id, COALESCE(u.username, 'Admin'), COALESCE(c.visibility, 'private'),
		       (SELECT COUNT(*) FROM zabbix_shares WHERE config_id = c.id),
		       COALESCE(zs.permission, '')
		FROM zabbix_configs c
		LEFT JOIN users u ON c.user_id = u.id
		LEFT JOIN zabbix_shares zs ON c.id = zs.config_id AND zs.user_id = $1
		WHERE c.visibility = 'public' OR c.user_id = $1 OR zs.user_id = $1
		ORDER BY c.name ASC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.ZabbixConfig
	for rows.Next() {
		var c domain.ZabbixConfig
		var sharePerm string
		if err := rows.Scan(&c.ID, &c.Name, &c.Host, &c.APIToken, &c.IsActive, &c.CreatedAt,
			&c.UserID, &c.OwnerUsername, &c.Visibility, &c.SharesCount, &sharePerm); err != nil {
			return nil, err
		}
		c.UserPermission = sharePerm
		c.IsOwner = c.UserID != nil && *c.UserID == userID
		list = append(list, c)
	}
	return list, rows.Err()
}

// GetByID returns a decrypted config after checking the caller's access
func (r *ZabbixRepository) GetByID(ctx context.Context, id string) (*domain.ZabbixConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	var c domain.ZabbixConfig
	err = pool.QueryRow(ctx, `
		SELECT id, name, host, api_token, is_active, created_at, user_id, COALESCE(visibility, 'private')
		FROM zabbix_configs WHERE id = $1`, id).
		Scan(&c.ID, &c.Name, &c.Host, &c.APIToken, &c.IsActive, &c.CreatedAt, &c.UserID, &c.Visibility)
	if err != nil {
		return nil, err
	}
	if err := RequireConnectionAccess(ctx, "zabbix_configs", "zabbix_shares", "config_id", c.ID, "read"); err != nil {
		return nil, err
	}
	c.APIToken, err = config.DecryptText(c.APIToken)
	if err != nil {
		return nil, fmt.Errorf("cannot decrypt Zabbix API token: %w", err)
	}
	return &c, nil
}

// GetForQuery resolves the requested config, or the first active one visible to the caller
func (r *ZabbixRepository) GetForQuery(ctx context.Context, id string) (*domain.ZabbixConfig, error) {
	if id != "" {
		return r.GetByID(ctx, id)
	}
	user := domain.UserFromContext(ctx)
	userID, userRole := 0, ""
	if user != nil {
		userID, userRole = user.ID, user.Role
	}
	list, err := r.List(ctx, userID, userRole)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].IsActive {
			return r.GetByID(ctx, list[i].ID)
		}
	}
	return nil, fmt.Errorf("no active Zabbix connection configured")
}

func (r *ZabbixRepository) Save(ctx context.Context, c domain.ZabbixConfig, userID int, userRole string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	if c.ID != "" {
		var existingOwner *int
		if err := pool.QueryRow(ctx, "SELECT user_id FROM zabbix_configs WHERE id = $1", c.ID).Scan(&existingOwner); err == nil &&
			!domain.IsAdminRole(userRole) && userID > 0 {
			if existingOwner == nil || *existingOwner != userID {
				var perm string
				if err := pool.QueryRow(ctx, "SELECT permission FROM zabbix_shares WHERE config_id = $1 AND user_id = $2", c.ID, userID).Scan(&perm); err != nil || perm != "manage" {
					return fmt.Errorf("you do not have permission to edit this configuration")
				}
			}
		}
	}

	if c.Visibility == "" {
		c.Visibility = "private"
	}
	if c.APIToken == "********" || c.APIToken == "••••••••" {
		c.APIToken = ""
	}
	encryptedToken, err := config.EncryptText(c.APIToken)
	if err != nil {
		return fmt.Errorf("cannot encrypt Zabbix API token: %w", err)
	}

	var assignedUserID *int
	if userID > 0 {
		assignedUserID = &userID
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO zabbix_configs (id, name, host, api_token, is_active, user_id, visibility)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			host = EXCLUDED.host,
			api_token = CASE WHEN EXCLUDED.api_token != '' THEN EXCLUDED.api_token ELSE zabbix_configs.api_token END,
			is_active = EXCLUDED.is_active,
			visibility = COALESCE(NULLIF(EXCLUDED.visibility, ''), zabbix_configs.visibility)`,
		c.ID, c.Name, c.Host, encryptedToken, c.IsActive, assignedUserID, c.Visibility)
	return err
}

// GetActive returns the active Zabbix connection for background metric polling
func (r *ZabbixRepository) GetActive(ctx context.Context) (*domain.ZabbixConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	var id string
	if err := pool.QueryRow(ctx, `SELECT id FROM zabbix_configs WHERE is_active = true ORDER BY created_at ASC LIMIT 1`).Scan(&id); err != nil {
		return nil, fmt.Errorf("no active Zabbix connection configured")
	}
	return r.GetByID(ctx, id)
}

func (r *ZabbixRepository) SetActive(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `UPDATE zabbix_configs SET is_active = false`); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE zabbix_configs SET is_active = true WHERE id = $1`, id)
	return err
}

func (r *ZabbixRepository) Delete(ctx context.Context, id string, userID int, userRole string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	if !domain.IsAdminRole(userRole) && userID > 0 {
		var ownerID *int
		if err := pool.QueryRow(ctx, "SELECT user_id FROM zabbix_configs WHERE id = $1", id).Scan(&ownerID); err != nil {
			return fmt.Errorf("configuration not found")
		}
		if ownerID == nil || *ownerID != userID {
			var perm string
			if err := pool.QueryRow(ctx, "SELECT permission FROM zabbix_shares WHERE config_id = $1 AND user_id = $2", id, userID).Scan(&perm); err != nil || perm != "manage" {
				return fmt.Errorf("you do not have permission to delete this configuration")
			}
		}
	}
	_, err = pool.Exec(ctx, "DELETE FROM zabbix_configs WHERE id = $1", id)
	return err
}
