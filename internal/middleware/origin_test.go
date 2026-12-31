package middleware

import "testing"

// A rejected WebSocket upgrade or CORS preflight reaches the browser as an
// unexplained code 1006, so the same-origin rule must accept the panel on any
// port while still refusing foreign hostnames.
func TestIsAllowedOrigin(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		host   string
		want   bool
	}{
		{"no origin header", "", "panel.local", true},
		{"same host", "https://panel.local", "panel.local", true},
		{"same host and port", "https://panel.local:8443", "panel.local:8443", true},
		{"proxy dropped the port", "https://panel.local:8443", "panel.local", true},
		{"plain http on another port", "http://10.20.3.1:8088", "10.20.3.1", true},
		{"ipv6 host", "https://[fd00::1]:443", "[fd00::1]:8443", true},
		{"foreign host", "https://evil.example", "panel.local", false},
		{"lookalike host", "https://panel.local.evil.example", "panel.local", false},
		{"unparseable origin", "://panel.local", "panel.local", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsAllowedOrigin(tc.origin, tc.host); got != tc.want {
				t.Fatalf("IsAllowedOrigin(%q, %q) = %v, want %v", tc.origin, tc.host, got, tc.want)
			}
		})
	}
}
