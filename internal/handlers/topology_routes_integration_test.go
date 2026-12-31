package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/database"
	"go-hephaestus/internal/handlers"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/repository"

	"github.com/gin-gonic/gin"
)

// Runs only with the CI PostgreSQL service. Sheets are the root of the topology
// module, so their CRUD route is exercised end to end, including that a deleted
// sheet is gone and that visibility falls back to `private`.
func TestTopologySheetRoutes(t *testing.T) {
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
		Database: "hcp_topology_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role) VALUES (1, 'topology-test-owner', 'x', 'ADMIN') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	handler := handlers.NewTopologyHandler(repository.NewTopologyRepository(), nil, nil)

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("userId", 1)
		c.Set("userRole", "ADMIN")
		c.Next()
	})
	engine.GET("/topology/sheets", handler.ListSheets)
	engine.POST("/topology/sheets", handler.CreateSheet)
	engine.DELETE("/topology/sheets/:id", handler.DeleteSheet)

	call := func(method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var payload []byte
		if body != nil {
			payload, err = json.Marshal(body)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	created := call(http.MethodPost, "/topology/sheets", map[string]any{
		"name":       "topology-test-sheet",
		"sortOrder":  3,
		"visibility": "not-a-value",
	})
	if created.Code != http.StatusOK {
		t.Fatalf("create returned %d: %s", created.Code, created.Body.String())
	}
	var createBody struct {
		Data struct {
			ID         int    `json:"id"`
			Name       string `json:"name"`
			SortOrder  int    `json:"sortOrder"`
			Visibility string `json:"visibility"`
			IsOwner    bool   `json:"isOwner"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createBody); err != nil {
		t.Fatalf("create body: %v", err)
	}
	id := createBody.Data.ID
	if id == 0 || createBody.Data.Name != "topology-test-sheet" {
		t.Fatalf("create returned %+v", createBody)
	}
	if createBody.Data.SortOrder != 3 || createBody.Data.Visibility != "private" || !createBody.Data.IsOwner {
		t.Fatalf("create did not apply the defaults: %+v", createBody.Data)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		if pool, err := database.GetPool(); err == nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM topology_sheets WHERE id = $1`, id)
		}
	})

	listed := call(http.MethodGet, "/topology/sheets", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list returned %d: %s", listed.Code, listed.Body.String())
	}
	var listBody struct {
		Data []struct {
			ID int `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("list body: %v", err)
	}
	found := false
	for _, sheet := range listBody.Data {
		if sheet.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("list did not return the created sheet: %s", listed.Body.String())
	}

	if deleted := call(http.MethodDelete, "/topology/sheets/"+strconv.Itoa(id), nil); deleted.Code != http.StatusOK {
		t.Fatalf("delete returned %d: %s", deleted.Code, deleted.Body.String())
	}

	after := call(http.MethodGet, "/topology/sheets", nil)
	if after.Code != http.StatusOK {
		t.Fatalf("list after delete returned %d: %s", after.Code, after.Body.String())
	}
	listBody.Data = nil
	if err := json.Unmarshal(after.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("list after delete body: %v", err)
	}
	for _, sheet := range listBody.Data {
		if sheet.ID == id {
			t.Fatalf("sheet still listed after delete: %s", after.Body.String())
		}
	}
}
