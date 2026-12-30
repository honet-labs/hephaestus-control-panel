package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"go-hephaestus/internal/repository"

	"github.com/gin-gonic/gin"
)

// ActivityLogMiddleware records every mutating API request in activity_logs so
// the audit trail covers all CRUD without each handler repeating the call.
func ActivityLogMiddleware(userRepo *repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			c.Next()
			return
		}

		route := c.FullPath()
		if route == "" {
			route = c.Request.URL.Path
		}
		// Auth and user management already write their own detailed entries.
		if isAuditedElsewhere(route) {
			c.Next()
			return
		}

		c.Next()

		status := "SUCCESS"
		details := fmt.Sprintf("%s %s", c.Request.Method, route)
		if code := c.Writer.Status(); code >= http.StatusBadRequest {
			status = "FAILED"
			details += fmt.Sprintf(" (HTTP %d)", code)
		}

		var userID *int
		if raw, ok := c.Get("userId"); ok {
			if id, ok := raw.(int); ok {
				userID = &id
			}
		}
		_ = userRepo.LogActivity(c.Request.Context(), auditModule(route), auditAction(c.Request.Method, route), details, status, userID, c.ClientIP())
	}
}

func isAuditedElsewhere(route string) bool {
	for _, prefix := range []string{"/api/v1/auth", "/api/v1/setup", "/api/v1/settings/users"} {
		if strings.HasPrefix(route, prefix) {
			return true
		}
	}
	return false
}

var auditModuleNames = map[string]string{
	"backup":        "Backup",
	"connections":   "Connections",
	"docker":        "Docker",
	"firewall":      "Firewall",
	"haproxy":       "HAProxy",
	"ipam":          "IPAM",
	"opensearch":    "OpenSearch",
	"opentelemetry": "OpenTelemetry",
	"otel":          "OpenTelemetry",
	"prometheus":    "Prometheus",
	"remote-host":   "Remote Server",
	"reports":       "Reports",
	"settings":      "Settings",
	"snmp":          "SNMP",
	"status-pages":  "Status Pages",
	"topology":      "Topology",
	"vaultwarden":   "Vaultwarden",
	"vm-inventory":  "Server Inventory",
	"wireguard":     "WireGuard",
}

func auditModule(route string) string {
	rest := strings.TrimPrefix(route, "/api/v1/")
	segment := strings.SplitN(rest, "/", 2)[0]
	if name, ok := auditModuleNames[segment]; ok {
		return name
	}
	if segment == "" {
		return "API"
	}
	return strings.ToUpper(segment[:1]) + segment[1:]
}

var auditVerbs = map[string]string{
	"apply":    "Apply",
	"deploy":   "Deploy",
	"execute":  "Execute",
	"reload":   "Reload",
	"restart":  "Restart",
	"run":      "Run",
	"start":    "Start",
	"stop":     "Stop",
	"sync":     "Sync",
	"test":     "Test",
	"upload":   "Upload",
	"validate": "Validate",
}

func auditAction(method, route string) string {
	segments := strings.Split(strings.Trim(route, "/"), "/")
	last := segments[len(segments)-1]
	if verb, ok := auditVerbs[last]; ok {
		return verb
	}
	switch method {
	case http.MethodPost:
		return "Create"
	case http.MethodPut, http.MethodPatch:
		return "Update"
	case http.MethodDelete:
		return "Delete"
	}
	return method
}
