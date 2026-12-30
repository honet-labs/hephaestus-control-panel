package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"

	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/repository"

	"github.com/gin-gonic/gin"
)

// Security keys in app_config. The lists are JSON string arrays of IPs/CIDRs.
const (
	ipAllowlistKey = "security_ip_allowlist"
	ipBlocklistKey = "security_ip_blocklist"
)

// ParseIPRules validates IPs and CIDRs and returns them normalized.
func ParseIPRules(rules []string) ([]string, error) {
	out := make([]string, 0, len(rules))
	for _, raw := range rules {
		rule := strings.TrimSpace(raw)
		if rule == "" {
			continue
		}
		if strings.Contains(rule, "/") {
			_, ipnet, err := net.ParseCIDR(rule)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %q", rule)
			}
			out = append(out, ipnet.String())
			continue
		}
		ip := net.ParseIP(rule)
		if ip == nil {
			return nil, fmt.Errorf("invalid IP address %q", rule)
		}
		out = append(out, ip.String())
	}
	return out, nil
}

// IPRulesMatch reports whether ip matches any rule.
func IPRulesMatch(ip net.IP, rules []string) bool {
	for _, rule := range rules {
		if strings.Contains(rule, "/") {
			if _, ipnet, err := net.ParseCIDR(rule); err == nil && ipnet.Contains(ip) {
				return true
			}
			continue
		}
		if parsed := net.ParseIP(rule); parsed != nil && parsed.Equal(ip) {
			return true
		}
	}
	return false
}

// LoadIPAccessRules returns the stored lists. A read error means no rules, so a
// broken settings row cannot lock every operator out.
func LoadIPAccessRules(ctx context.Context, repo *repository.ConfigRepository) (allow, block []string) {
	decode := func(key string, dst *[]string) {
		raw, err := repo.GetAppConfig(ctx, key)
		if err != nil || strings.TrimSpace(raw) == "" {
			return
		}
		if err := json.Unmarshal([]byte(raw), dst); err != nil {
			logger.Warn("Security", fmt.Sprintf("ignoring malformed %s: %v", key, err))
		}
	}
	decode(ipAllowlistKey, &allow)
	decode(ipBlocklistKey, &block)
	return allow, block
}

func SaveIPAccessRules(ctx context.Context, repo *repository.ConfigRepository, allow, block []string) error {
	encode := func(value []string) (string, error) {
		if value == nil {
			value = []string{}
		}
		raw, err := json.Marshal(value)
		return string(raw), err
	}
	allowJSON, err := encode(allow)
	if err != nil {
		return err
	}
	blockJSON, err := encode(block)
	if err != nil {
		return err
	}
	if err := repo.SetAppConfig(ctx, ipAllowlistKey, allowJSON); err != nil {
		return err
	}
	return repo.SetAppConfig(ctx, ipBlocklistKey, blockJSON)
}

// IPAccessMiddleware enforces the blocklist (wins always) and the allowlist
// (when non-empty only listed addresses pass) for API and login requests.
// Rules are read per request; the auth check already hits the database.
func IPAccessMiddleware(configRepo *repository.ConfigRepository, userRepo *repository.UserRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		allow, block := LoadIPAccessRules(c.Request.Context(), configRepo)
		if len(allow) == 0 && len(block) == 0 {
			c.Next()
			return
		}
		ip := net.ParseIP(strings.TrimSpace(GetRealClientIP(c)))
		if ip == nil {
			c.Next()
			return
		}
		blocked := IPRulesMatch(ip, block)
		if !blocked && len(allow) > 0 {
			blocked = !IPRulesMatch(ip, allow)
		}
		if !blocked {
			c.Next()
			return
		}
		if c.Request.URL.Path == "/api/v1/auth/login" {
			logger.Warn("Security", fmt.Sprintf("Login blocked by IP access rules for %s", ip.String()))
			_ = userRepo.LogActivity(c.Request.Context(), "Security", "Login Blocked",
				fmt.Sprintf("Login attempt from %s rejected by IP access rules", ip.String()), "FAILED", nil, ip.String())
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"success": false,
			"error":   "Forbidden",
			"message": "Your IP address is not permitted to access this panel.",
		})
	}
}
