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
func setupStatusPageRepoDB(t *testing.T) (*pgxpool.Pool, context.Context) {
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
		Database: "hcp_repository_test_status_page",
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

// A public status page is addressed by slug, so the slug must be unique and
// looked up case-insensitively. Incidents are upserted, and the "active only"
// filter is what the public page shows.
func TestStatusPageRepositoryLifecycle(t *testing.T) {
	pool, ctx := setupStatusPageRepoDB(t)
	repo := NewStatusPageRepository()

	const (
		pageID = "repo-test-page"
		slug   = "repo-test-status-page"
	)
	if _, err := pool.Exec(ctx, `DELETE FROM status_pages WHERE id = $1 OR LOWER(slug) = $2`, pageID, slug); err != nil {
		t.Fatalf("pre-cleanup: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM status_pages WHERE id = $1 OR LOWER(slug) = $2`, pageID, slug)
	})

	page := &domain.StatusPage{ID: pageID, Title: "Repo Test Page", Slug: slug, IsPublic: true, IsPublished: true}
	if err := repo.CreatePage(ctx, page); err != nil {
		t.Fatalf("CreatePage: %v", err)
	}
	if page.RefreshInterval != 60 || page.Theme != "auto" {
		t.Fatalf("CreatePage defaults = %+v", page)
	}

	bySlug, err := repo.GetPageBySlug(ctx, "REPO-TEST-STATUS-PAGE")
	if err != nil {
		t.Fatalf("GetPageBySlug: %v", err)
	}
	if bySlug.ID != pageID || bySlug.Title != "Repo Test Page" {
		t.Fatalf("GetPageBySlug returned %+v", bySlug)
	}

	if err := repo.CreatePage(ctx, &domain.StatusPage{ID: "repo-test-page-dup", Title: "dup", Slug: slug}); err == nil {
		t.Fatal("duplicate slug was accepted")
	}

	group := &domain.StatusPageGroup{ID: "repo-test-group", PageID: pageID, Name: "Core", SortOrder: 1}
	if err := repo.SaveGroup(ctx, group); err != nil {
		t.Fatalf("SaveGroup: %v", err)
	}
	groups, err := repo.ListGroups(ctx, pageID)
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(groups) != 1 || groups[0].Name != "Core" {
		t.Fatalf("ListGroups returned %+v", groups)
	}

	item := &domain.StatusPageItem{
		ID: "repo-test-item", PageID: pageID, GroupID: &group.ID, Name: "API",
		SourceType: "prometheus", SourceConfig: map[string]interface{}{"query": "up"},
	}
	if err := repo.SaveItem(ctx, item); err != nil {
		t.Fatalf("SaveItem: %v", err)
	}
	items, err := repo.ListItems(ctx, pageID)
	if err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	if len(items) != 1 || items[0].GroupID == nil || *items[0].GroupID != group.ID || items[0].SourceConfig["query"] != "up" {
		t.Fatalf("ListItems returned %+v", items)
	}

	incident := &domain.StatusPageIncident{
		ID: "repo-test-incident", PageID: pageID, Title: "Degraded",
		Status: "investigating", Severity: "minor", IsActive: true,
	}
	if err := repo.SaveIncident(ctx, incident); err != nil {
		t.Fatalf("SaveIncident: %v", err)
	}
	active, err := repo.ListIncidents(ctx, pageID, true)
	if err != nil {
		t.Fatalf("ListIncidents active: %v", err)
	}
	if len(active) != 1 || active[0].Title != "Degraded" {
		t.Fatalf("ListIncidents active returned %+v", active)
	}

	incident.IsActive = false
	if err := repo.SaveIncident(ctx, incident); err != nil {
		t.Fatalf("SaveIncident resolve: %v", err)
	}
	if active, err = repo.ListIncidents(ctx, pageID, true); err != nil {
		t.Fatalf("ListIncidents active after resolve: %v", err)
	}
	if len(active) != 0 {
		t.Fatalf("resolved incident still listed as active: %+v", active)
	}
	all, err := repo.ListIncidents(ctx, pageID, false)
	if err != nil {
		t.Fatalf("ListIncidents all: %v", err)
	}
	if len(all) != 1 || all[0].IsActive {
		t.Fatalf("ListIncidents all returned %+v", all)
	}

	if err := repo.DeleteItem(ctx, item.ID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if err := repo.DeleteGroup(ctx, group.ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if err := repo.DeleteIncident(ctx, incident.ID); err != nil {
		t.Fatalf("DeleteIncident: %v", err)
	}
	if items, _ := repo.ListItems(ctx, pageID); len(items) != 0 {
		t.Fatalf("items survived delete: %+v", items)
	}
	if groups, _ := repo.ListGroups(ctx, pageID); len(groups) != 0 {
		t.Fatalf("groups survived delete: %+v", groups)
	}
	if all, _ := repo.ListIncidents(ctx, pageID, false); len(all) != 0 {
		t.Fatalf("incidents survived delete: %+v", all)
	}

	if err := repo.DeletePage(ctx, pageID); err != nil {
		t.Fatalf("DeletePage: %v", err)
	}
	if _, err := repo.GetPageByID(ctx, pageID); err == nil {
		t.Fatal("GetPageByID returned a deleted page")
	}
}
