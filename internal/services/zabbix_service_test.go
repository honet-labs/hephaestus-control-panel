package services

import (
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
