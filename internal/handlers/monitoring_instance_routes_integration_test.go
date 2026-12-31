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
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

// Runs only with the CI PostgreSQL service (HCP_AUDIT_POSTGRES=1 and the
// HCP_AUDIT_POSTGRES_* variables). Monitoring instances feed the dashboard and
// the event engine, so the CRUD route is exercised end to end: create, list,
// read, delete, and a 404 after the delete.
func TestMonitoringInstanceRoutes(t *testing.T) {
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
		Database: "hcp_monitoring_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role) VALUES (1, 'monitoring-test-owner', 'x', 'ADMIN') ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	gin.SetMode(gin.TestMode)
	service := services.NewMonitoringInstanceService(
		repository.NewMonitoringInstanceRepository(),
		repository.NewRemoteHostRepository(),
		nil, // Prometheus: not contacted for a metrics-free CRUD path
		nil, // worker pool
		nil, // VPS service
		nil, // Zabbix repository
		nil, // Zabbix service
	)
	handler := handlers.NewMonitoringInstanceHandler(service)

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("userId", 1)
		c.Set("userRole", "ADMIN")
		c.Next()
	})
	engine.POST("/monitoring/instances", handler.CreateInstance)
	engine.GET("/monitoring/instances", handler.ListInstances)
	engine.GET("/monitoring/instances/:id", handler.GetInstance)
	engine.DELETE("/monitoring/instances/:id", handler.DeleteInstance)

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

	created := call(http.MethodPost, "/monitoring/instances", map[string]any{
		"name":         "monitoring-test-instance",
		"host":         "192.0.2.30",
		"port":         9100,
		"metricSource": "prometheus",
		"groupName":    "monitoring-test",
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create returned %d: %s", created.Code, created.Body.String())
	}
	var createBody struct {
		Data struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createBody); err != nil {
		t.Fatalf("create body: %v", err)
	}
	id := createBody.Data.ID
	if id == "" || createBody.Data.Name != "monitoring-test-instance" {
		t.Fatalf("create returned %+v", createBody)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		if pool, err := database.GetPool(); err == nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM monitoring_instances WHERE id = $1`, id)
		}
	})

	listed := call(http.MethodGet, "/monitoring/instances?metrics=false", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list returned %d: %s", listed.Code, listed.Body.String())
	}
	var listBody struct {
		Data []struct {
			ID string `json:"id"`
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
		t.Fatalf("list did not return the created instance: %s", listed.Body.String())
	}

	fetched := call(http.MethodGet, "/monitoring/instances/"+id, nil)
	if fetched.Code != http.StatusOK {
		t.Fatalf("get returned %d: %s", fetched.Code, fetched.Body.String())
	}

	if unknown := call(http.MethodGet, "/monitoring/instances/inst-missing", nil); unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown id returned %d, want 404", unknown.Code)
	}

	if deleted := call(http.MethodDelete, "/monitoring/instances/"+id, nil); deleted.Code != http.StatusOK {
		t.Fatalf("delete returned %d: %s", deleted.Code, deleted.Body.String())
	}
	if after := call(http.MethodGet, "/monitoring/instances/"+id, nil); after.Code != http.StatusNotFound {
		t.Fatalf("instance still readable after delete: %d", after.Code)
	}
}
