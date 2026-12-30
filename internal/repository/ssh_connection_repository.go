package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
)

// SSHConnectionRepository is the host registry for WireGuard and HAProxy.
// It is deliberately separate from remote_host_configs, which stays the Remote
// Server inventory: only hosts registered in Connections appear in the VPN and
// load balancer target dropdowns.
type SSHConnectionRepository struct{}

func NewSSHConnectionRepository() *SSHConnectionRepository {
	return &SSHConnectionRepository{}
}

func newSSHConnectionID() (string, error) {
	buf := make([]byte, 5)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "sshc-" + hex.EncodeToString(buf), nil
}

// List returns connection metadata without any credential material.
func (r *SSHConnectionRepository) List(ctx context.Context) ([]domain.RemoteHostConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `SELECT id, name, host, port, username, auth_type, created_at
		FROM ssh_connections ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.RemoteHostConfig{}
	for rows.Next() {
		var c domain.RemoteHostConfig
		if err := rows.Scan(&c.ID, &c.Name, &c.Host, &c.Port, &c.Username, &c.AuthType, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.GroupName = "Connections"
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetRawByID returns a connection with decrypted credentials for SSH dialing.
func (r *SSHConnectionRepository) GetRawByID(ctx context.Context, id string) (*domain.RemoteHostConfig, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}
	var c domain.RemoteHostConfig
	err = pool.QueryRow(ctx, `SELECT id, name, host, port, username, auth_type, password_enc, ssh_key_enc, created_at
		FROM ssh_connections WHERE id = $1`, id).
		Scan(&c.ID, &c.Name, &c.Host, &c.Port, &c.Username, &c.AuthType, &c.Password, &c.SSHKey, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	if c.Password != nil && *c.Password != "" {
		if plain, err := config.DecryptText(*c.Password); err == nil {
			c.Password = &plain
		}
	}
	if c.SSHKey != nil && *c.SSHKey != "" {
		if plain, err := config.DecryptText(*c.SSHKey); err == nil {
			c.SSHKey = &plain
		}
	}
	c.Name = strings.TrimSpace(c.Name)
	c.Host = strings.TrimSpace(c.Host)
	c.Username = strings.TrimSpace(c.Username)
	c.GroupName = "Connections"
	return &c, nil
}

// Save creates or updates an SSH connection. Empty or masked credentials keep
// the stored value, so editing a host never wipes its password by omission.
func (r *SSHConnectionRepository) Save(ctx context.Context, c domain.RemoteHostConfig, userID int) (*domain.RemoteHostConfig, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Host = strings.TrimSpace(c.Host)
	c.Username = strings.TrimSpace(c.Username)
	if c.Name == "" || c.Host == "" || c.Username == "" {
		return nil, fmt.Errorf("name, host, and username are required")
	}
	if len(c.Name) > 120 {
		return nil, fmt.Errorf("connection name is too long")
	}
	if c.Port <= 0 || c.Port > 65535 {
		c.Port = 22
	}
	if c.AuthType != "key" {
		c.AuthType = "password"
	}

	var encPassword, encKey *string
	if c.Password != nil {
		value := strings.TrimSpace(*c.Password)
		if value != "" && value != "********" {
			enc, err := config.EncryptText(value)
			if err != nil {
				return nil, fmt.Errorf("cannot encrypt SSH password: %w", err)
			}
			encPassword = &enc
		}
	}
	if c.SSHKey != nil {
		value := strings.TrimSpace(*c.SSHKey)
		if value != "" && value != "********" {
			enc, err := config.EncryptText(value)
			if err != nil {
				return nil, fmt.Errorf("cannot encrypt SSH key: %w", err)
			}
			encKey = &enc
		}
	}

	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	if c.ID == "" {
		id, err := newSSHConnectionID()
		if err != nil {
			return nil, err
		}
		_, err = pool.Exec(ctx, `INSERT INTO ssh_connections
			(id, name, host, port, username, auth_type, password_enc, ssh_key_enc, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, 0))`,
			id, c.Name, c.Host, c.Port, c.Username, c.AuthType, encPassword, encKey, userID)
		if err != nil {
			return nil, err
		}
		c.ID = id
	} else {
		res, err := pool.Exec(ctx, `UPDATE ssh_connections SET
			name = $2, host = $3, port = $4, username = $5, auth_type = $6,
			password_enc = COALESCE($7, password_enc),
			ssh_key_enc = COALESCE($8, ssh_key_enc),
			updated_at = now()
			WHERE id = $1`,
			c.ID, c.Name, c.Host, c.Port, c.Username, c.AuthType, encPassword, encKey)
		if err != nil {
			return nil, err
		}
		if res.RowsAffected() == 0 {
			return nil, fmt.Errorf("SSH connection not found")
		}
	}
	return r.GetRawByID(ctx, c.ID)
}

func (r *SSHConnectionRepository) Delete(ctx context.Context, id string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	res, err := pool.Exec(ctx, `DELETE FROM ssh_connections WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("SSH connection not found")
	}
	return nil
}

func (r *SSHConnectionRepository) Exists(ctx context.Context, id string) bool {
	if id == "" {
		return false
	}
	pool, err := database.GetPool()
	if err != nil {
		return false
	}
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ssh_connections WHERE id = $1)`, id).Scan(&exists); err != nil {
		return false
	}
	return exists
}
