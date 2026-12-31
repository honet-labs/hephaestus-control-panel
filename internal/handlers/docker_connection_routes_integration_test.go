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

// Runs only with the CI PostgreSQL service (HCP_AUDIT_POSTGRES=1 and the
// HCP_AUDIT_POSTGRES_* variables). Docker connections carry SSH credentials
// from the Connections registry, so the routes are checked for the rule that
// matters: the password goes in, and never comes back out on a list.
func TestDockerConnectionRoutes(t *testing.T) {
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
		Database: "hcp_docker_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role) VALUES (1, 'docker-test-owner', 'x', 'ADMIN') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	// A nil Docker service is fine: these routes only touch the registry.
	handler := handlers.NewDockerHandler(nil, repository.NewDockerRepository(), nil)

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("userId", 1)
		c.Set("userRole", "ADMIN")
		c.Next()
	})
	engine.GET("/docker/connections", handler.ListConnections)
	engine.POST("/docker/connections", handler.SaveConnection)
	engine.DELETE("/docker/connections/:id", handler.DeleteConnection)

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

	const password = "docker-s3cr3t"
	saved := call(http.MethodPost, "/docker/connections", map[string]any{
		"name":        "docker-test-connection",
		"hostType":    "ssh",
		"sshHost":     "192.0.2.40",
		"sshPort":     22,
		"sshUser":     "operator",
		"sshAuth":     "password",
		"sshPassword": password,
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("save returned %d: %s", saved.Code, saved.Body.String())
	}
	var savedBody struct {
		Data struct {
			ID          string  `json:"id"`
			Driver      string  `json:"driver"`
			SSHPassword *string `json:"sshPassword"`
		} `json:"data"`
	}
	if err := json.Unmarshal(saved.Body.Bytes(), &savedBody); err != nil {
		t.Fatalf("save body: %v", err)
	}
	id := savedBody.Data.ID
	if id == "" {
		t.Fatalf("save returned no id: %s", saved.Body.String())
	}
	if savedBody.Data.SSHPassword != nil {
		t.Fatalf("save echoed the SSH password: %s", saved.Body.String())
	}
	if savedBody.Data.Driver != "ssh" {
		t.Fatalf("driver alias not reconciled: %q", savedBody.Data.Driver)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		if pool, err := database.GetPool(); err == nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM docker_connections WHERE id = $1`, id)
		}
	})

	listed := call(http.MethodGet, "/docker/connections", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list returned %d: %s", listed.Code, listed.Body.String())
	}
	if bytes.Contains(listed.Body.Bytes(), []byte(password)) {
		t.Fatalf("list leaked the SSH password: %s", listed.Body.String())
	}
	var listBody struct {
		Data []struct {
			ID     string `json:"id"`
			Driver string `json:"driver"`
		} `json:"data"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("list body: %v", err)
	}
	found := false
	for _, item := range listBody.Data {
		if item.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("list did not return the saved connection: %s", listed.Body.String())
	}

	if deleted := call(http.MethodDelete, "/docker/connections/"+id, nil); deleted.Code != http.StatusOK {
		t.Fatalf("delete returned %d: %s", deleted.Code, deleted.Body.String())
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM docker_connections WHERE id = $1`, id).Scan(&count); err != nil {
		t.Fatalf("count after delete: %v", err)
	}
	if count != 0 {
		t.Fatalf("connection still stored after delete: %d rows", count)
	}
}
