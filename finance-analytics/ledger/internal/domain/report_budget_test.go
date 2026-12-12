package domain

import (
	"math"
	"testing"
)

func TestCategorySummaryApplyBudget(t *testing.T) {
	tests := []struct {
		name          string
		amount        float64
		limit         float64
		wantRemaining float64
		wantPercent   float64
		wantError     bool
	}{
		{
			name:          "partially used",
			amount:        300,
			limit:         1000,
			wantRemaining: 700,
			wantPercent:   30,
		},
		{
			name:          "fully used",
			amount:        1000,
			limit:         1000,
			wantRemaining: 0,
			wantPercent:   100,
		},
		{
			name:          "budget lowered below spending",
			amount:        1200,
			limit:         1000,
			wantRemaining: -200,
			wantPercent:   120,
		},
		{
			name:          "no spending",
			amount:        0,
			limit:         1000,
			wantRemaining: 1000,
			wantPercent:   0,
		},
		{
			name:      "zero limit",
			limit:     0,
			wantError: true,
		},
		{
			name:      "negative limit",
			limit:     -100,
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := CategorySummary{
				Category: "food",
				Amount:   tt.amount,
			}

			err := summary.ApplyBudget(Budget{
				Category: "food",
				Limit:    tt.limit,
				Period:   "month",
			})

			if tt.wantError {
				if err == nil {
					t.Fatal("expected validation error")
				}

				if summary.Budget != nil ||
					summary.Remaining != nil ||
					summary.BudgetUsedPercent != nil {
					t.Fatal("invalid budget must not populate summary fields")
				}

				return
			}

			if err != nil {
				t.Fatalf("ApplyBudget: %v", err)
			}

			if summary.Budget == nil ||
				summary.Remaining == nil ||
				summary.BudgetUsedPercent == nil {
				t.Fatal("budget fields are not populated")
			}

			if *summary.Budget != tt.limit {
				t.Errorf("budget = %v, want %v", *summary.Budget, tt.limit)
			}

			if math.Abs(*summary.Remaining-tt.wantRemaining) > 1e-9 {
				t.Errorf(
					"remaining = %v, want %v",
					*summary.Remaining,
					tt.wantRemaining,
				)
			}

			if math.Abs(*summary.BudgetUsedPercent-tt.wantPercent) > 1e-9 {
				t.Errorf(
					"percent = %v, want %v",
					*summary.BudgetUsedPercent,
					tt.wantPercent,
				)
			}
		})
	}
}
