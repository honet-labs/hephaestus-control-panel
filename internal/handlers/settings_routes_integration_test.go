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

// Runs only with the CI PostgreSQL service. The admin screen is the only place
// accounts are created, so the user list, the role change and the delete route
// run end to end, and so does a custom role's create/list/delete.
func TestSettingsUserAndRoleRoutes(t *testing.T) {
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
		Database: "hcp_settings_test",
	}}
	if err := database.InitDatabase(ctx, cfg); err != nil {
		t.Fatalf("InitDatabase: %v", err)
	}
	pool, err := database.GetPool()
	if err != nil {
		t.Fatalf("GetPool: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, username, password_hash, role, created_at)
		VALUES (1, 'settings-test-admin', 'x', 'ADMIN', NOW()), (2, 'settings-test-target', 'x', 'VIEWER', NOW())
		ON CONFLICT (id) DO NOTHING`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		if pool, err := database.GetPool(); err == nil {
			_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE id = 2`)
			_, _ = pool.Exec(cleanCtx, `DELETE FROM system_roles WHERE name = 'settings-test-role'`)
		}
	})

	gin.SetMode(gin.TestMode)
	handler := handlers.NewSettingsHandler(nil, repository.NewUserRepository(), nil, nil, nil)

	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set("userId", 1)
		c.Set("userRole", "ADMIN")
		c.Set("username", "settings-test-admin")
		c.Next()
	})
	engine.GET("/settings/users", handler.ListUsers)
	engine.PUT("/settings/users/:id/role", handler.UpdateUserRole)
	engine.DELETE("/settings/users/:id", handler.DeleteUser)
	engine.GET("/settings/roles", handler.ListRoles)
	engine.POST("/settings/roles", handler.SaveRole)
	engine.DELETE("/settings/roles/:id", handler.DeleteRole)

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

	type userList struct {
		Data []struct {
			ID   int    `json:"id"`
			Role string `json:"role"`
		} `json:"data"`
	}
	roleOf := func(users userList, id int) string {
		for _, u := range users.Data {
			if u.ID == id {
				return u.Role
			}
		}
		return ""
	}

	listed := call(http.MethodGet, "/settings/users", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list users returned %d: %s", listed.Code, listed.Body.String())
	}
	var users userList
	if err := json.Unmarshal(listed.Body.Bytes(), &users); err != nil {
		t.Fatalf("list users body: %v", err)
	}
	if roleOf(users, 1) != "ADMIN" || roleOf(users, 2) != "VIEWER" {
		t.Fatalf("list users returned %s", listed.Body.String())
	}

	if res := call(http.MethodPut, "/settings/users/2/role", map[string]any{"role": "OPERATOR"}); res.Code != http.StatusOK {
		t.Fatalf("update role returned %d: %s", res.Code, res.Body.String())
	}
	listed = call(http.MethodGet, "/settings/users", nil)
	users = userList{}
	if err := json.Unmarshal(listed.Body.Bytes(), &users); err != nil {
		t.Fatalf("list users body: %v", err)
	}
	if roleOf(users, 2) != "OPERATOR" {
		t.Fatalf("role change was not stored: %s", listed.Body.String())
	}

	if res := call(http.MethodDelete, "/settings/users/1", nil); res.Code != http.StatusBadRequest {
		t.Fatalf("deleting yourself returned %d: %s", res.Code, res.Body.String())
	}
	if res := call(http.MethodDelete, "/settings/users/2", nil); res.Code != http.StatusOK {
		t.Fatalf("delete user returned %d: %s", res.Code, res.Body.String())
	}

	created := call(http.MethodPost, "/settings/roles", map[string]any{
		"name":        "settings-test-role",
		"description": "temporary",
		"permissions": map[string]string{"docker": "read"},
	})
	if created.Code != http.StatusOK {
		t.Fatalf("save role returned %d: %s", created.Code, created.Body.String())
	}
	var roleBody struct {
		Data struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &roleBody); err != nil {
		t.Fatalf("save role body: %v", err)
	}
	if roleBody.Data.ID == 0 {
		t.Fatalf("save role returned no id: %s", created.Body.String())
	}

	if res := call(http.MethodPost, "/settings/roles", map[string]any{"name": "  "}); res.Code != http.StatusBadRequest {
		t.Fatalf("blank role name returned %d: %s", res.Code, res.Body.String())
	}

	roles := call(http.MethodGet, "/settings/roles", nil)
	if roles.Code != http.StatusOK {
		t.Fatalf("list roles returned %d: %s", roles.Code, roles.Body.String())
	}
	var roleList struct {
		Data []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(roles.Body.Bytes(), &roleList); err != nil {
		t.Fatalf("list roles body: %v", err)
	}
	found := false
	for _, role := range roleList.Data {
		if role.ID == roleBody.Data.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("list roles did not return the saved role: %s", roles.Body.String())
	}

	if res := call(http.MethodDelete, "/settings/roles/"+strconv.Itoa(roleBody.Data.ID), nil); res.Code != http.StatusOK {
		t.Fatalf("delete role returned %d: %s", res.Code, res.Body.String())
	}
}
