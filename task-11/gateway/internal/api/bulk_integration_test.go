//go:build integration

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"ledger/service"
)

func TestBulkIntegrationPartialSuccess(t *testing.T) {
	svc := resetAPITestLedger(t)
	handler := newTestHandler(svc)
	createTestBudget(t, handler)

	recorder := performTestRequest(
		t,
		handler,
		http.MethodPost,
		"/api/transactions/bulk?workers=3",
		`[
			{
				"amount":100,
				"category":"food",
				"description":"accepted purchase",
				"date":"2043-01-15"
			},
			{
				"amount":0,
				"category":"food",
				"date":"2043-01-15"
			},
			{
				"amount":200,
				"category":"food",
				"date":"bad-date"
			}
		]`,
	)
	requireTestStatus(t, recorder, http.StatusOK)

	var summary service.BulkImportSummary
	if err := json.Unmarshal(recorder.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode bulk summary: %v", err)
	}

	if summary.Accepted != 1 || summary.Rejected != 2 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if len(summary.Errors) != 2 {
		t.Fatalf("expected two errors, got %+v", summary.Errors)
	}

	for i, wantIndex := range []int{1, 2} {
		if summary.Errors[i].Index != wantIndex {
			t.Fatalf(
				"error %d: index=%d, want=%d",
				i,
				summary.Errors[i].Index,
				wantIndex,
			)
		}
		if summary.Errors[i].Error == "" {
			t.Fatalf("error %d has an empty message", i)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	transactions, err := svc.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("list saved transactions: %v", err)
	}
	if len(transactions) != 1 {
		t.Fatalf("expected one saved transaction, got %+v", transactions)
	}

	saved := transactions[0]
	if saved.ID <= 0 ||
		saved.Amount != 100 ||
		saved.Category != "food" ||
		saved.Description != "accepted purchase" ||
		saved.Date.Format("2006-01-02") != "2043-01-15" {
		t.Fatalf("unexpected saved transaction: %+v", saved)
	}
}

func TestBulkIntegrationSharedBudget(t *testing.T) {
	svc := resetAPITestLedger(t)
	handler := newTestHandler(svc)
	createTestBudget(t, handler)

	recorder := performTestRequest(
		t,
		handler,
		http.MethodPost,
		"/api/transactions/bulk?workers=2",
		`[
			{
				"amount":3000,
				"category":"food",
				"description":"first",
				"date":"2043-01-15"
			},
			{
				"amount":3000,
				"category":"food",
				"description":"second",
				"date":"2043-01-15"
			}
		]`,
	)
	requireTestStatus(t, recorder, http.StatusOK)

	var summary service.BulkImportSummary
	if err := json.Unmarshal(recorder.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode bulk summary: %v", err)
	}

	if summary.Accepted != 1 || summary.Rejected != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if len(summary.Errors) != 1 {
		t.Fatalf("expected one error, got %+v", summary.Errors)
	}

	rejected := summary.Errors[0]
	if rejected.Index != 0 && rejected.Index != 1 {
		t.Fatalf("unexpected rejected index: %d", rejected.Index)
	}
	if !strings.Contains(rejected.Error, service.ErrBudgetExceeded.Error()) {
		t.Fatalf("expected budget error, got %q", rejected.Error)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	transactions, err := svc.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("list saved transactions: %v", err)
	}
	if len(transactions) != 1 {
		t.Fatalf("expected one saved transaction, got %+v", transactions)
	}

	saved := transactions[0]
	if saved.ID <= 0 ||
		saved.Amount != 3000 ||
		saved.Category != "food" ||
		saved.Date.Format("2006-01-02") != "2043-01-15" {
		t.Fatalf("unexpected saved transaction: %+v", saved)
	}

	wantDescription := "first"
	if rejected.Index == 0 {
		wantDescription = "second"
	}
	if saved.Description != wantDescription {
		t.Fatalf(
			"saved description=%q, want=%q; rejected index=%d",
			saved.Description,
			wantDescription,
			rejected.Index,
		)
	}
}
