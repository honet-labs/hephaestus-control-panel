package middleware

import (
	"net/http"
	"testing"
)

func TestAuditClassification(t *testing.T) {
	cases := []struct {
		method, route, module, action string
	}{
		{http.MethodPost, "/api/v1/wireguard/:id/peers", "WireGuard", "Create"},
		{http.MethodPut, "/api/v1/haproxy/:id/config", "HAProxy", "Update"},
		{http.MethodDelete, "/api/v1/remote-host/:id", "Remote Server", "Delete"},
		{http.MethodPost, "/api/v1/haproxy/:id/apply", "HAProxy", "Apply"},
		{http.MethodPost, "/api/v1/backup/databases/:id/restore", "Backup", "Create"},
		{http.MethodPatch, "/api/v1/snmp/targets", "SNMP", "Update"},
	}
	for _, tc := range cases {
		if got := auditModule(tc.route); got != tc.module {
			t.Errorf("module(%s) = %q, want %q", tc.route, got, tc.module)
		}
		if got := auditAction(tc.method, tc.route); got != tc.action {
			t.Errorf("action(%s %s) = %q, want %q", tc.method, tc.route, got, tc.action)
		}
	}
	if !isAuditedElsewhere("/api/v1/auth/login") || isAuditedElsewhere("/api/v1/wireguard/:id/peers") {
		t.Errorf("isAuditedElsewhere misclassifies routes")
	}
}
