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
// HCP_AUDIT_POSTGRES_* variables). It proves the two halves of the fail-closed
// credential rule at the database boundary: a masked save must not overwrite the
// stored ciphertext, and an unreadable ciphertext must be an error instead of a
// password that silently fails to log in.
func TestRemoteHostSecretsFailClosed(t *testing.T) {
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

	// Separate database so the shared CI database is never mutated.
	cfg := &config.Config{DB: config.DBConfig{
		Host:     "127.0.0.1",
		Port:     port,
		User:     os.Getenv("HCP_AUDIT_POSTGRES_USER"),
		Password: os.Getenv("HCP_AUDIT_POSTGRES_PASSWORD"),
		Database: "hcp_repository_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}

	const hostID = "rhc-secret-test"
	// remote_host_configs.user_id is a foreign key; the host needs an owner.
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role) VALUES (1, 'secret-test-owner', 'x', 'ADMIN') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM remote_host_configs WHERE id = $1`, hostID); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		if pool, err := database.GetPool(); err == nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM remote_host_configs WHERE id = $1`, hostID)
		}
	})

	repo := NewRemoteHostRepository()
	password := "s3cr3t-password"
	host := domain.RemoteHostConfig{
		ID:       hostID,
		Name:     "secret-test",
		Host:     "192.0.2.10",
		Port:     22,
		Username: "root",
		AuthType: "password",
		Password: &password,
	}
	if err := repo.Save(ctx, host, 1, "ADMIN"); err != nil {
		t.Fatalf("Save: %v", err)
	}

	stored, err := repo.GetRawByID(ctx, hostID)
	if err != nil {
		t.Fatalf("GetRawByID: %v", err)
	}
	if stored.Password == nil || *stored.Password != password {
		t.Fatalf("password did not round-trip, got %v", stored.Password)
	}

	// The UI sends the mask back unchanged when the user does not edit the secret.
	mask := "********"
	host.Password = &mask
	if err := repo.Save(ctx, host, 1, "ADMIN"); err != nil {
		t.Fatalf("masked Save: %v", err)
	}
	afterMask, err := repo.GetRawByID(ctx, hostID)
	if err != nil {
		t.Fatalf("GetRawByID after masked save: %v", err)
	}
	if afterMask.Password == nil || *afterMask.Password != password {
		t.Fatalf("masked save overwrote the stored secret: %v", afterMask.Password)
	}

	// A value in ciphertext shape but with an unusable key material must surface
	// as an error rather than being used as a password.
	if _, err := pool.Exec(ctx, `UPDATE remote_host_configs SET password = $1 WHERE id = $2`, "zz:zz:zz", hostID); err != nil {
		t.Fatalf("corrupt ciphertext: %v", err)
	}
	if _, err := repo.GetRawByID(ctx, hostID); err == nil {
		t.Fatalf("GetRawByID accepted an undecryptable password instead of failing")
	} else if want := "cannot decrypt"; !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to mention %q", err, want)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM remote_host_configs WHERE id = $1`, hostID); err != nil {
		t.Fatalf("cleanup rows: %v", err)
	}
}
