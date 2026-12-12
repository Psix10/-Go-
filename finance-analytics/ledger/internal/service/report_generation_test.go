package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"ledger/internal/domain"
)

type versionedReportCacheStub struct {
	reportCacheStub
	generation      int64
	generationErr   error
	generationCalls int
}

func (c *versionedReportCacheStub) Generation(
	_ context.Context,
) (int64, error) {
	c.generationCalls++
	return c.generation, c.generationErr
}

func (c *versionedReportCacheStub) Invalidate(
	_ context.Context,
) error {
	return nil
}

var _ domain.ReportCacheGeneration = (*versionedReportCacheStub)(nil)

func TestReportKeyUsesGeneration(t *testing.T) {
	repository := &reportRepositoryStub{}
	cache := &versionedReportCacheStub{generation: 7}
	svc := NewReportService(repository, cache, nil)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)

	if _, err := svc.GetReportSummary(
		context.Background(),
		date,
		date,
	); err != nil {
		t.Fatal(err)
	}

	want := "report:summary:v3:7:2026-11-10:2026-11-10"

	if cache.key != want {
		t.Errorf("cache key = %q, want %q", cache.key, want)
	}

	if cache.getCalls != 1 || cache.setCalls != 1 {
		t.Errorf(
			"get/set calls = %d/%d, want 1/1",
			cache.getCalls,
			cache.setCalls,
		)
	}
}

func TestReportGenerationErrorBypassesCache(t *testing.T) {
	repository := &reportRepositoryStub{}
	cache := &versionedReportCacheStub{
		reportCacheStub: reportCacheStub{
			found: true,
			report: domain.ReportSummary{
				Total: 99,
			},
		},
		generationErr: errors.New("redis unavailable"),
	}
	svc := NewReportService(repository, cache, nil)

	date := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)

	report, err := svc.GetReportSummary(context.Background(), date, date)
	if err != nil {
		t.Fatal(err)
	}

	if report.Total != 0 {
		t.Errorf("total = %v, want 0 from database calculation", report.Total)
	}

	if repository.calls != 1 {
		t.Errorf("repository calls = %d, want 1", repository.calls)
	}

	if cache.getCalls != 0 || cache.setCalls != 0 {
		t.Errorf(
			"cache get/set calls = %d/%d, want 0/0",
			cache.getCalls,
			cache.setCalls,
		)
	}
}
