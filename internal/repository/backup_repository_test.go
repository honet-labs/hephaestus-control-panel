package repository

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/logger"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Runs only with the CI PostgreSQL service (HCP_AUDIT_POSTGRES=1 and the
// HCP_AUDIT_POSTGRES_* variables). Uses its own database so the shared CI
// database is never mutated.
func setupBackupRepoDB(t *testing.T) (*pgxpool.Pool, context.Context) {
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
		Database: "hcp_repository_test_backup",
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

// The history list backs the backup UI paging and the stuck-run reconciliation,
// which assumes newest-first order and a real row count. CreateHistory always
// inserts status 'running' with CompletedAt empty, and UpdateHistoryStatus is
// the only thing that closes a run.
func TestBackupRepositoryHistoryLifecycle(t *testing.T) {
	pool, ctx := setupBackupRepoDB(t)
	repo := NewBackupRepository()

	const idPrefix = "repo-test-bh-%"
	if _, err := pool.Exec(ctx, `DELETE FROM backup_history WHERE id LIKE $1`, idPrefix); err != nil {
		t.Fatalf("pre-cleanup: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM backup_history WHERE id LIKE $1`, idPrefix)
	})

	ids := []string{"repo-test-bh-1", "repo-test-bh-2", "repo-test-bh-3"}
	for i, id := range ids {
		if err := repo.CreateHistory(ctx, domain.BackupHistoryEntry{
			ID: id, DBName: "app", DBType: "postgres", DestType: "s3", Filename: id + ".sql.gz",
		}); err != nil {
			t.Fatalf("CreateHistory %s: %v", id, err)
		}
		// CreateHistory always stamps NOW(); space the rows so newest-first is testable.
		if _, err := pool.Exec(ctx, `UPDATE backup_history SET started_at = NOW() - ($1 * INTERVAL '1 hour') WHERE id = $2`, len(ids)-i, id); err != nil {
			t.Fatalf("seed started_at %s: %v", id, err)
		}
	}

	newest, err := repo.GetHistoryEntry(ctx, ids[2])
	if err != nil {
		t.Fatalf("GetHistoryEntry: %v", err)
	}
	if newest.Status != "running" || newest.CompletedAt != nil {
		t.Fatalf("fresh history entry = %+v, want running without completed_at", newest)
	}

	page, total, err := repo.ListHistory(ctx, 2, 0)
	if err != nil {
		t.Fatalf("ListHistory: %v", err)
	}
	if total != len(ids) {
		t.Fatalf("ListHistory total = %d, want %d", total, len(ids))
	}
	if len(page) != 2 || page[0].ID != ids[2] || page[1].ID != ids[1] {
		t.Fatalf("ListHistory page 1 = %+v, want %s then %s", page, ids[2], ids[1])
	}

	rest, _, err := repo.ListHistory(ctx, 2, 2)
	if err != nil {
		t.Fatalf("ListHistory offset: %v", err)
	}
	if len(rest) != 1 || rest[0].ID != ids[0] {
		t.Fatalf("ListHistory page 2 = %+v, want only %s", rest, ids[0])
	}

	if err := repo.UpdateHistoryStatus(ctx, ids[2], "success", 4096, nil); err != nil {
		t.Fatalf("UpdateHistoryStatus: %v", err)
	}
	finished, err := repo.GetHistoryEntry(ctx, ids[2])
	if err != nil {
		t.Fatalf("GetHistoryEntry after status: %v", err)
	}
	if finished.Status != "success" || finished.FileSize != 4096 || finished.CompletedAt == nil {
		t.Fatalf("finished history entry = %+v", finished)
	}

	if err := repo.DeleteHistory(ctx, ids[1]); err != nil {
		t.Fatalf("DeleteHistory: %v", err)
	}
	if _, err := repo.GetHistoryEntry(ctx, ids[1]); err == nil {
		t.Fatal("GetHistoryEntry returned a deleted row")
	}
}
