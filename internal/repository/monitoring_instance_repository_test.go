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
func setupMonitoringRepoDB(t *testing.T) (*pgxpool.Pool, context.Context) {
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
		Database: "hcp_repository_test_monitoring",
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

// Create is the only path that fills the column defaults the poller and the
// list query depend on (port 8889, group Default, metric source ssh, private
// visibility). The poll interval itself is not stored here: it lives in
// MonitoringInstanceService, so there is no stored value to assert.
func TestMonitoringInstanceRepositoryCRUD(t *testing.T) {
	pool, ctx := setupMonitoringRepoDB(t)
	repo := NewMonitoringInstanceRepository()

	const id = "repo-test-instance"
	if _, err := pool.Exec(ctx, `DELETE FROM monitoring_instances WHERE id = $1`, id); err != nil {
		t.Fatalf("pre-cleanup: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM monitoring_instances WHERE id = $1`, id)
	})

	inst := &domain.MonitoringInstance{ID: id, Name: "repo-test", Host: "192.0.2.50"}
	if err := repo.Create(ctx, inst); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if inst.Port != 8889 || inst.GroupName != "Default" || inst.MetricSource != "ssh" || inst.Visibility != "private" {
		t.Fatalf("Create defaults = %+v", inst)
	}

	got, err := repo.GetByID(ctx, id, 1, "ADMIN")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Name != "repo-test" || got.Host != "192.0.2.50" || got.Port != 8889 || got.UserPermission != "manage" {
		t.Fatalf("GetByID returned %+v", got)
	}

	got.Port = 9100
	got.MetricSource = "prometheus"
	got.Notes = "updated by repository test"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	after, err := repo.GetByID(ctx, id, 1, "ADMIN")
	if err != nil {
		t.Fatalf("GetByID after update: %v", err)
	}
	if after.Port != 9100 || after.MetricSource != "prometheus" || after.Notes != "updated by repository test" {
		t.Fatalf("update did not apply: %+v", after)
	}

	if err := repo.Delete(ctx, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.GetByID(ctx, id, 1, "ADMIN"); err == nil {
		t.Fatal("GetByID returned a deleted instance")
	}
	if err := repo.Delete(ctx, id); err == nil {
		t.Fatal("Delete reported success for a missing instance")
	}
}
