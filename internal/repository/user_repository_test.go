package repository

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/logger"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs only with the CI PostgreSQL service (HCP_AUDIT_POSTGRES=1 and the
// HCP_AUDIT_POSTGRES_* variables). Uses its own database so parallel or repeated
// runs never collide on the shared CI database.
func setupUserRepoDB(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	if os.Getenv("HCP_AUDIT_POSTGRES") != "1" {
		t.Skip("isolated PostgreSQL test not enabled")
	}
	port, err := strconv.Atoi(os.Getenv("HCP_AUDIT_POSTGRES_PORT"))
	if err != nil {
		t.Fatalf("HCP_AUDIT_POSTGRES_PORT: %v", err)
	}
	logger.InitLogger(t.TempDir())

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)

	cfg := &config.Config{DB: config.DBConfig{
		Host:     "127.0.0.1",
		Port:     port,
		User:     os.Getenv("HCP_AUDIT_POSTGRES_USER"),
		Password: os.Getenv("HCP_AUDIT_POSTGRES_PASSWORD"),
		Database: "hcp_repository_test_users",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	return pool, ctx
}

// Sessions are the only proof of login, so this covers the storage rules the
// auth path depends on: a duplicate username cannot exist, an expired or
// revoked token never resolves, and a role change is visible through the
// system_roles permission join.
func TestUserRepositoryAccountAndSessions(t *testing.T) {
	pool, ctx := setupUserRepoDB(t)
	repo := NewUserRepository()

	const username = "repo-test-user"
	cleanup := func(ctx context.Context) {
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE username = $1`, username)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE username = $1`, username); err != nil {
		t.Fatalf("pre-cleanup: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cleanup(cleanCtx)
	})

	created, err := repo.Create(ctx, username, "hash-one", "OPERATOR", false)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 || created.Username != username || created.Role != "OPERATOR" {
		t.Fatalf("Create returned %+v", created)
	}

	if _, err := repo.Create(ctx, username, "hash-two", "OPERATOR", false); err == nil {
		t.Fatal("duplicate username was accepted")
	}

	const token = "repo-test-session-token"
	session, err := repo.CreateSession(ctx, created.ID, token, time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if session.UserID != created.ID {
		t.Fatalf("CreateSession returned user %d, want %d", session.UserID, created.ID)
	}

	stored, owner, err := repo.GetSessionByToken(ctx, token)
	if err != nil {
		t.Fatalf("GetSessionByToken: %v", err)
	}
	if stored.UserID != created.ID || owner.Username != username {
		t.Fatalf("GetSessionByToken returned %+v / %+v", stored, owner)
	}

	const expiredToken = "repo-test-expired-token"
	if _, err := repo.CreateSession(ctx, created.ID, expiredToken, -time.Minute); err != nil {
		t.Fatalf("CreateSession expired: %v", err)
	}
	if _, _, err := repo.GetSessionByToken(ctx, expiredToken); err == nil {
		t.Fatal("expired session was accepted")
	}

	if err := repo.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, _, err := repo.GetSessionByToken(ctx, token); err == nil {
		t.Fatal("revoked session was accepted")
	}

	if err := repo.UpdateUserRole(ctx, created.ID, "VIEWER"); err != nil {
		t.Fatalf("UpdateUserRole: %v", err)
	}
	updated, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if updated.Role != "VIEWER" {
		t.Fatalf("role after update = %q, want VIEWER", updated.Role)
	}
	if updated.Permissions["backup"] != "none" {
		t.Fatalf("VIEWER permissions did not come from system_roles: %v", updated.Permissions)
	}
}
