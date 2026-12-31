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
// HCP_AUDIT_POSTGRES_* variables). The connection registry is what WireGuard
// and HAProxy are allowed to touch, so its handler is exercised end to end:
// create, list, and the guard that turns an unknown id into 404 instead of an
// SSH attempt.
func TestSSHConnectionRoutes(t *testing.T) {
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
		Database: "hcp_handlers_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role) VALUES (1, 'handler-test-owner', 'x', 'ADMIN') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	repo := repository.NewSSHConnectionRepository()
	engine := gin.New()
	// The handlers read the caller from the context, which the real router
	// fills from the session; the test supplies the same values directly.
	engine.Use(func(c *gin.Context) {
		c.Set("userId", 1)
		c.Set("userRole", "ADMIN")
		c.Next()
	})
	engine.GET("/api/v1/ssh-connections", handlers.NewSSHConnectionHandler(repo, nil).List)
	engine.POST("/api/v1/ssh-connections", handlers.NewSSHConnectionHandler(repo, nil).Save)
	engine.DELETE("/api/v1/ssh-connections/:id", handlers.NewSSHConnectionHandler(repo, nil).Delete)
	engine.GET("/api/v1/wireguard/:id", handlers.NewWireGuardHandler(repo, nil).GetConfig)

	body := map[string]any{
		"name":     "handler-test-host",
		"host":     "192.0.2.10",
		"port":     22,
		"username": "operator",
		"authType": "password",
		"password": "s3cr3t",
	}
	created := doJSON(t, engine, http.MethodPost, "/api/v1/ssh-connections", body)
	if created.Code != http.StatusOK {
		t.Fatalf("create: status %d, body %s", created.Code, created.Body)
	}
	var saveResp struct {
		Success bool `json:"success"`
		Data    struct {
			ID       string  `json:"id"`
			Password *string `json:"password"`
			SSHKey   *string `json:"sshKey"`
		} `json:"data"`
	}
	decode(t, created, &saveResp)
	if !saveResp.Success || saveResp.Data.ID == "" {
		t.Fatalf("create: unexpected response %s", created.Body)
	}
	if saveResp.Data.Password != nil || saveResp.Data.SSHKey != nil {
		t.Fatalf("create: credentials must not be echoed back, got %s", created.Body)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM ssh_connections WHERE id = $1`, saveResp.Data.ID)
	})

	listed := doJSON(t, engine, http.MethodGet, "/api/v1/ssh-connections", nil)
	if listed.Code != http.StatusOK || !bytes.Contains(listed.Body.Bytes(), []byte(saveResp.Data.ID)) {
		t.Fatalf("list: status %d, body %s", listed.Code, listed.Body)
	}
	if bytes.Contains(listed.Body.Bytes(), []byte("s3cr3t")) {
		t.Fatalf("list: password leaked in %s", listed.Body)
	}

	if gone := doJSON(t, engine, http.MethodGet, "/api/v1/wireguard/sshc-doesnotexist", nil); gone.Code != http.StatusNotFound {
		t.Fatalf("wireguard guard: status %d, want 404 (body %s)", gone.Code, gone.Body)
	}

	if deleted := doJSON(t, engine, http.MethodDelete, "/api/v1/ssh-connections/"+saveResp.Data.ID, nil); deleted.Code != http.StatusOK {
		t.Fatalf("delete: status %d, body %s", deleted.Code, deleted.Body)
	}
	if reused := doJSON(t, engine, http.MethodGet, "/api/v1/wireguard/"+saveResp.Data.ID, nil); reused.Code != http.StatusNotFound {
		t.Fatalf("wireguard after delete: status %d, want 404 (body %s)", reused.Code, reused.Body)
	}
}

func doJSON(t *testing.T, engine *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	engine.ServeHTTP(res, req)
	return res
}

func decode(t *testing.T, res *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(res.Body.Bytes(), target); err != nil {
		t.Fatalf("decode %s: %v", res.Body, err)
	}
}
