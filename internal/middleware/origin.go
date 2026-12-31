package middleware

import (
	"net"
	"net/url"
	"strings"

	"go-hephaestus/internal/config"
)

// IsAllowedOrigin decides whether a browser Origin may talk to this server.
// Same-hostname requests are allowed regardless of port: the panel is served
// from several ports and behind a proxy that may drop the port from Host, and
// a mismatch there shows up to the user as a bare WebSocket code 1006. A
// different hostname still needs to be listed in the configured allow-list.
func IsAllowedOrigin(origin, requestHost string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true // non-browser client, or a same-origin request without Origin
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}

	if strings.EqualFold(u.Host, requestHost) || strings.EqualFold(u.Hostname(), hostWithoutPort(requestHost)) {
		return true
	}

	cfg := config.GetConfig()
	if cfg == nil {
		return false
	}
	for _, allowed := range cfg.AllowedOrigins {
		trimmed := strings.TrimSpace(allowed)
		if trimmed == "" {
			continue
		}
		if strings.EqualFold(origin, trimmed) {
			return true
		}
	}
	if cfg.Env != "production" && ginDevOrigin(origin) {
		return true
	}
	return false
}

func ginDevOrigin(origin string) bool {
	switch origin {
	case "http://localhost:5173", "http://127.0.0.1:5173",
		"http://localhost:3000", "http://127.0.0.1:3000":
		return true
	}
	return false
}

// hostWithoutPort strips a trailing :port so a proxied Host header can be
// compared with a browser Origin.
func hostWithoutPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}
