package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-hephaestus/internal/core/domain"
)

func TestDownsamplePoints(t *testing.T) {
	points := make([]domain.ReportDataPoint, 0, 1000)
	for i := 0; i < 1000; i++ {
		points = append(points, domain.ReportDataPoint{
			Timestamp: time.Unix(int64(i), 0).UTC().Format(time.RFC3339),
			Value:     float64(i),
		})
	}
	out := downsamplePoints(points, 240)
	if len(out) > 240 {
		t.Fatalf("expected <= 240 points, got %d", len(out))
	}
	if len(out) == 0 {
		t.Fatal("expected non-empty downsampled series")
	}
	// bucket averages grow monotonically for a monotonic input
	if out[0].Value >= out[len(out)-1].Value {
		t.Fatalf("expected increasing averages, got %v..%v", out[0].Value, out[len(out)-1].Value)
	}
}

func TestZabbixWindow(t *testing.T) {
	cases := map[string]time.Duration{
		"1h":  time.Hour,
		"24h": 24 * time.Hour,
		"7d":  7 * 24 * time.Hour,
		"30d": 30 * 24 * time.Hour,
	}
	for in, want := range cases {
		start, end, _ := zabbixWindow(in)
		if d := end.Sub(start); d < want-time.Minute || d > want+time.Minute {
			t.Fatalf("%s: expected ~%v window, got %v", in, want, d)
		}
	}
}

func TestZabbixVersionCalledWithoutAuthorization(t *testing.T) {
	var authHeaders []string
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		paths = append(paths, r.URL.Path)
		var req map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req["method"] == "apiinfo.version" {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "result": "7.0.4", "id": 1})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"jsonrpc": "2.0", "result": []interface{}{}, "id": 1})
	}))
	defer srv.Close()

	svc := NewZabbixService(nil)
	version, err := svc.TestConnection(context.Background(), srv.URL+"/api_jsonrpc.php", "secret-token")
	if err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}
	if version != "7.0.4" {
		t.Fatalf("unexpected version %q", version)
	}
	if len(authHeaders) != 2 {
		t.Fatalf("expected 2 RPC calls, got %d", len(authHeaders))
	}
	if authHeaders[0] != "" {
		t.Fatalf("apiinfo.version must not send Authorization header, got %q", authHeaders[0])
	}
	if authHeaders[1] != "Bearer secret-token" {
		t.Fatalf("authenticated call must send token, got %q", authHeaders[1])
	}
	for _, p := range paths {
		if p != "/api_jsonrpc.php" {
			t.Fatalf("unexpected endpoint path %q", p)
		}
	}
}
