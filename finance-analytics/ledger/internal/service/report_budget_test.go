package service

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"ledger/internal/domain"
)

type reportBudgetRepositoryStub struct {
	items []domain.Budget
	err   error
	calls int
}

var _ domain.BudgetRepository = (*reportBudgetRepositoryStub)(nil)

func (s *reportBudgetRepositoryStub) Upsert(
	_ context.Context,
	_ domain.Budget,
) error {
	return errors.New("unexpected Upsert call")
}

func (s *reportBudgetRepositoryStub) GetByCategory(
	_ context.Context,
	_ string,
) (domain.Budget, error) {
	return domain.Budget{}, errors.New("unexpected GetByCategory call")
}

func (s *reportBudgetRepositoryStub) List(
	ctx context.Context,
) ([]domain.Budget, error) {
	s.calls++

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return s.items, s.err
}

func TestReportSummaryBudgetIntegration(t *testing.T) {
	storageErr := errors.New("budget storage unavailable")

	tests := []struct {
		name            string
		from            string
		budgetCategory  string
		budgetErr       error
		cacheHit        bool
		wantBudget      bool
		wantBudgetCalls int
		wantSetCalls    int
	}{
		{
			name:            "budget found",
			from:            "2026-11-01",
			budgetCategory:  "food",
			wantBudget:      true,
			wantBudgetCalls: 1,
			wantSetCalls:    1,
		},
		{
			name:            "category without budget",
			from:            "2026-11-01",
			budgetCategory:  "transport",
			wantBudgetCalls: 1,
			wantSetCalls:    1,
		},
		{
			name:           "multiple months",
			from:           "2026-10-01",
			budgetCategory: "food",
			wantSetCalls:   1,
		},
		{
			name:            "budget repository error",
			from:            "2026-11-01",
			budgetErr:       storageErr,
			wantBudgetCalls: 1,
		},
		{
			name:       "cache hit skips budgets",
			from:       "2026-11-01",
			cacheHit:   true,
			wantBudget: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, err := time.Parse("2006-01-02", tt.from)
			if err != nil {
				t.Fatal(err)
			}

			to := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

			repository := &reportRepositoryStub{
				categories: []domain.CategorySummary{
					{Category: "food", Amount: 300},
				},
			}

			budgets := &reportBudgetRepositoryStub{
				items: []domain.Budget{
					{
						Category: tt.budgetCategory,
						Limit:    1000,
						Period:   "month",
					},
				},
				err: tt.budgetErr,
			}

			cachedCategory := domain.CategorySummary{
				Category: "food",
				Amount:   300,
			}

			if err := cachedCategory.ApplyBudget(domain.Budget{
				Category: "food",
				Limit:    1000,
				Period:   "month",
			}); err != nil {
				t.Fatal(err)
			}

			cache := &reportCacheStub{
				found: tt.cacheHit,
				report: domain.ReportSummary{
					From:       tt.from,
					To:         "2026-11-30",
					Total:      300,
					Categories: []domain.CategorySummary{cachedCategory},
				},
			}

			svc := NewReportService(repository, cache, budgets)

			report, err := svc.GetReportSummary(
				context.Background(),
				from,
				to,
			)

			if budgets.calls != tt.wantBudgetCalls {
				t.Errorf(
					"budget calls = %d, want %d",
					budgets.calls,
					tt.wantBudgetCalls,
				)
			}

			if cache.setCalls != tt.wantSetCalls {
				t.Errorf(
					"cache set calls = %d, want %d",
					cache.setCalls,
					tt.wantSetCalls,
				)
			}

			if tt.budgetErr != nil {
				if !errors.Is(err, tt.budgetErr) {
					t.Fatalf("error = %v, want %v", err, tt.budgetErr)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if report.Total != 300 || len(report.Categories) != 1 {
				t.Fatalf("unexpected report: %+v", report)
			}

			category := report.Categories[0]

			if tt.wantBudget {
				if category.Budget == nil ||
					category.Remaining == nil ||
					category.BudgetUsedPercent == nil {
					t.Fatal("budget fields are missing")
				}

				if *category.Budget != 1000 ||
					*category.Remaining != 700 ||
					math.Abs(*category.BudgetUsedPercent-30) > 1e-9 {
					t.Errorf("unexpected budget values: %+v", category)
				}

				if !tt.cacheHit {
					cached := cache.report.Categories[0]

					if cached.BudgetUsedPercent == nil ||
						math.Abs(*cached.BudgetUsedPercent-30) > 1e-9 {
						t.Error("report was cached without budget percentage")
					}
				}
			} else if category.Budget != nil ||
				category.Remaining != nil ||
				category.BudgetUsedPercent != nil {
				t.Errorf("budget fields must be absent: %+v", category)
			}

			if tt.cacheHit && repository.calls != 0 {
				t.Error("cache hit must not query report repository")
			}
		})
	}
}
