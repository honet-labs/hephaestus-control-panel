package services

import (
	"testing"
	"time"

	"go-hephaestus/internal/core/domain"
)

func TestStatusReportCache(t *testing.T) {
	svc := &StatusPageService{reportCache: make(map[string]cachedLiveReport)}

	if _, ok := svc.cachedReport("slug:missing"); ok {
		t.Fatalf("empty cache returned a report")
	}

	report := &domain.StatusPageLiveReport{PageID: "page-1", Slug: "demo"}
	svc.storeReport("slug:demo", report)
	if got, ok := svc.cachedReport("slug:demo"); !ok || got != report {
		t.Fatalf("stored report was not returned")
	}
	if _, ok := svc.cachedReport("id:page-1"); ok {
		t.Fatalf("cache keys must not alias between slug and id lookups")
	}

	svc.reportCache["slug:demo"] = cachedLiveReport{report: report, expires: time.Now().Add(-time.Second)}
	if _, ok := svc.cachedReport("slug:demo"); ok {
		t.Fatalf("expired report was returned")
	}

	for i := 0; i < 101; i++ {
		svc.reportCache[string(rune(i))] = cachedLiveReport{report: report, expires: time.Now().Add(time.Minute)}
	}
	svc.storeReport("slug:demo", report)
	if len(svc.reportCache) != 1 {
		t.Fatalf("overflowing cache was not reset, has %d entries", len(svc.reportCache))
	}
}
