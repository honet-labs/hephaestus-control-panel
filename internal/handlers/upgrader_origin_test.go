package handlers

import (
	"net/http/httptest"
	"testing"
)

// A rejected upgrade reaches the browser as an unexplained code 1006, so the
// same-origin check has to accept the panel no matter which port it is served
// on, including when a proxy forwards Host without that port.
func TestWebSocketCheckOrigin(t *testing.T) {
	tests := []struct {
		name   string
		host   string
		origin string
		want   bool
	}{
		{"non-browser client has no Origin", "panel.local", "", true},
		{"same origin", "panel.local", "https://panel.local", true},
		{"same origin with port", "panel.local:8443", "https://panel.local:8443", true},
		{"proxy stripped the port", "panel.local", "https://panel.local:8443", true},
		{"plain http on another port", "10.20.3.1", "http://10.20.3.1:8088", true},
		{"foreign host rejected", "panel.local", "https://evil.example", false},
		{"lookalike host rejected", "panel.local", "https://panel.local.evil.example", false},
		{"invalid origin rejected", "panel.local", "://panel.local", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/ws/remote-host", nil)
			r.Host = tc.host
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if got := upgrader.CheckOrigin(r); got != tc.want {
				t.Fatalf("CheckOrigin(host=%q, origin=%q) = %v, want %v", tc.host, tc.origin, got, tc.want)
			}
		})
	}
}
