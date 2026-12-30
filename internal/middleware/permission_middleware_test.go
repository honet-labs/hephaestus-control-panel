package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go-hephaestus/internal/core/domain"

	"github.com/gin-gonic/gin"
)

func runPermissionHandler(t *testing.T, mw gin.HandlerFunc, user any) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/probe", func(c *gin.Context) {
		// AuthMiddleware sets these three keys; mirror it so the gates see the
		// same context they see in production.
		if u, ok := user.(*domain.User); ok && u != nil {
			c.Set("user", u)
			c.Set("userId", u.ID)
			c.Set("userRole", u.Role)
		}
	}, mw, func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
	return rec
}

// The three states the API can return matter more than the message: 401 when
// there is no authenticated user, 403 when the permission is missing, 204 when
// the route may run.
func TestRequirePermissionMatrix(t *testing.T) {
	user := func(role string, perms map[string]string) *domain.User {
		return &domain.User{ID: 1, Username: "probe", Role: role, Permissions: perms}
	}

	tests := []struct {
		name    string
		user    any
		feature string
		action  string
		want    int
	}{
		{"missing user", nil, "wireguard_vpn", "read", http.StatusUnauthorized},
		{"wrong user type", "not-a-user", "wireguard_vpn", "read", http.StatusUnauthorized},
		{"owning role", user("ADMIN", nil), "wireguard_vpn", "manage", http.StatusNoContent},
		{"wildcard manage", user("OPERATOR", map[string]string{"*": "manage"}), "any_feature", "manage", http.StatusNoContent},
		{"read satisfies read", user("VIEWER", map[string]string{"wireguard_vpn": "read"}), "wireguard_vpn", "read", http.StatusNoContent},
		{"read denied manage", user("VIEWER", map[string]string{"wireguard_vpn": "read"}), "wireguard_vpn", "manage", http.StatusForbidden},
		{"manage satisfies read", user("OPERATOR", map[string]string{"wireguard_vpn": "manage"}), "wireguard_vpn", "read", http.StatusNoContent},
		{"manage satisfies write", user("OPERATOR", map[string]string{"wireguard_vpn": "manage"}), "wireguard_vpn", "write", http.StatusNoContent},
		{"explicit none denied", user("VIEWER", map[string]string{"wireguard_vpn": "none"}), "wireguard_vpn", "read", http.StatusForbidden},
		{"other feature does not leak", user("VIEWER", map[string]string{"reports": "manage"}), "wireguard_vpn", "read", http.StatusForbidden},
		{"case insensitive value", user("VIEWER", map[string]string{"wireguard_vpn": "READ"}), "wireguard_vpn", "read", http.StatusNoContent},
		{"unknown action denies", user("OPERATOR", map[string]string{"wireguard_vpn": "manage"}), "wireguard_vpn", "delete", http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := runPermissionHandler(t, RequirePermission(tc.feature, tc.action), tc.user)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestRequireAnyPermissionMatrix(t *testing.T) {
	features := []string{"server_inventory", "connections", "infrastructure"}
	operator := func(perms map[string]string) *domain.User {
		return &domain.User{ID: 2, Username: "probe", Role: "OPERATOR", Permissions: perms}
	}

	tests := []struct {
		name string
		user any
		want int
	}{
		{"admin bypasses feature list", &domain.User{ID: 1, Role: "ADMIN"}, http.StatusNoContent},
		{"first feature granted", operator(map[string]string{"server_inventory": "read"}), http.StatusNoContent},
		{"middle feature granted", operator(map[string]string{"connections": "read"}), http.StatusNoContent},
		{"manage on any feature satisfies read", operator(map[string]string{"infrastructure": "manage"}), http.StatusNoContent},
		{"read cannot satisfy manage", operator(map[string]string{"connections": "read"}), http.StatusForbidden},
		{"no listed feature", operator(map[string]string{"reports": "manage"}), http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			action := "read"
			if tc.name == "read cannot satisfy manage" {
				action = "manage"
			}
			rec := runPermissionHandler(t, RequireAnyPermission(features, action), tc.user)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestRequireRoleMatrix(t *testing.T) {
	tests := []struct {
		name string
		user any
		want int
	}{
		{"admin allowed", &domain.User{ID: 1, Role: "ADMIN"}, http.StatusNoContent},
		{"operator denied", &domain.User{ID: 2, Role: "OPERATOR"}, http.StatusForbidden},
		// RequireRole runs behind AuthMiddleware and answers 403 (not 401) when
		// the role key is absent; do not widen that to a redirect-friendly 401.
		{"no user", nil, http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := runPermissionHandler(t, RequireRole("ADMIN"), tc.user)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
