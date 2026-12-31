package repository

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/logger"
)

// Runs only with the CI PostgreSQL service (HCP_AUDIT_POSTGRES=1 and the
// HCP_AUDIT_POSTGRES_* variables). The connection registry feeds WireGuard,
// HAProxy and Docker-over-SSH, so its storage rules are checked here: the
// password is encrypted at rest, listing never returns credentials, and a masked
// edit keeps the stored password instead of wiping it.
func TestSSHConnectionRepositoryCredentials(t *testing.T) {
	if os.Getenv("HCP_AUDIT_POSTGRES") != "1" {
		t.Skip("isolated PostgreSQL test not enabled")
	}
	port, err := strconv.Atoi(os.Getenv("HCP_AUDIT_POSTGRES_PORT"))
	if err != nil {
		t.Fatalf("HCP_AUDIT_POSTGRES_PORT: %v", err)
	}

	t.Setenv("APP_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	logger.InitLogger(t.TempDir())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cfg := &config.Config{DB: config.DBConfig{
		Host:     "127.0.0.1",
		Port:     port,
		User:     os.Getenv("HCP_AUDIT_POSTGRES_USER"),
		Password: os.Getenv("HCP_AUDIT_POSTGRES_PASSWORD"),
		Database: "hcp_ssh_repo_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role) VALUES (1, 'ssh-repo-owner', 'x', 'ADMIN') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		if pool, err := database.GetPool(); err == nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM ssh_connections WHERE name LIKE 'ssh-repo-test%'`)
		}
	})

	repo := NewSSHConnectionRepository()
	password := "s3cr3t-password"
	saved, err := repo.Save(ctx, domain.RemoteHostConfig{
		Name:     "ssh-repo-test-host",
		Host:     "192.0.2.20",
		Port:     22,
		Username: "operator",
		AuthType: "password",
		Password: &password,
	}, 1)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.ID == "" {
		t.Fatal("Save returned no id")
	}
	if saved.Port != 22 || saved.Name != "ssh-repo-test-host" {
		t.Fatalf("Save returned %+v", saved)
	}

	var stored string
	if err := pool.QueryRow(ctx, `SELECT password_enc FROM ssh_connections WHERE id = $1`, saved.ID).Scan(&stored); err != nil {
		t.Fatalf("read ciphertext: %v", err)
	}
	if stored == password || strings.Contains(stored, password) {
		t.Fatalf("password stored in plaintext: %q", stored)
	}

	raw, err := repo.GetRawByID(ctx, saved.ID)
	if err != nil {
		t.Fatalf("GetRawByID: %v", err)
	}
	if raw.Password == nil || *raw.Password != password {
		t.Fatalf("GetRawByID did not decrypt the password: %+v", raw.Password)
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var listed *domain.RemoteHostConfig
	for i := range list {
		if list[i].ID == saved.ID {
			listed = &list[i]
		}
	}
	if listed == nil {
		t.Fatal("List did not return the saved connection")
	}
	if listed.Password != nil || listed.SSHKey != nil {
		t.Fatalf("List leaked credentials: %+v", listed)
	}

	// Editing the host without retyping the password must keep it.
	empty := ""
	updated, err := repo.Save(ctx, domain.RemoteHostConfig{
		ID:       saved.ID,
		Name:     "ssh-repo-test-host",
		Host:     "192.0.2.21",
		Port:     2222,
		Username: "operator",
		AuthType: "password",
		Password: &empty,
	}, 1)
	if err != nil {
		t.Fatalf("Save update: %v", err)
	}
	if updated.Host != "192.0.2.21" || updated.Port != 2222 {
		t.Fatalf("update did not apply: %+v", updated)
	}
	if updated.Password == nil || *updated.Password != password {
		t.Fatalf("masked update wiped the stored password: %+v", updated.Password)
	}

	if !repo.Exists(ctx, saved.ID) {
		t.Fatal("Exists returned false for a saved connection")
	}
	if err := repo.Delete(ctx, saved.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if repo.Exists(ctx, saved.ID) {
		t.Fatal("Exists returned true after delete")
	}
	if _, err := repo.GetRawByID(ctx, saved.ID); err == nil {
		t.Fatal("GetRawByID returned a deleted connection")
	}
}
