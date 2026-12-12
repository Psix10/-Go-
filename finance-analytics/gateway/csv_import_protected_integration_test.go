//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gateway/internal/auth"

	"ledger/app"
	"ledger/service"
)

func TestProtectedCSVImportIntegration(t *testing.T) {
	dsn := prepareProtectedCSVDatabase(
		t,
		"LEDGER_TEST_DATABASE_URL",
		"cashapp_ledger_test",
	)

	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if redisAddr == "" {
		t.Fatal("TEST_REDIS_ADDR must be set explicitly")
	}

	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("REDIS_ADDR", redisAddr)
	t.Setenv("REDIS_PASSWORD", os.Getenv("TEST_REDIS_PASSWORD"))
	t.Setenv("REDIS_DB", "15")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	svc, closeFn, err := app.New(ctx)
	if err != nil {
		t.Fatalf("initialize Ledger: %v", err)
	}
	t.Cleanup(func() {
		if err := closeFn(); err != nil {
			t.Errorf("close Ledger: %v", err)
		}
	})

	tokens, err := auth.NewTokenManager(strings.Repeat("x", 64), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	token, _, err := tokens.Issue(1, "csv-integration-user")
	if err != nil {
		t.Fatalf("issue test token: %v", err)
	}

	handler := newProtectedHandler(
		newProtectedCSVGRPCClient(t, svc),
		http.NotFoundHandler(),
		tokens,
	)

	request := func(method, path, contentType, body, bearer string) *httptest.ResponseRecorder {
		t.Helper()

		req := httptest.NewRequestWithContext(
			ctx, method, path, strings.NewReader(body),
		)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	csvBody := "amount,category,description,date\n" +
		"300,csv-protected,first,2024-01-15\n" +
		"300,csv-protected,second,2024-01-15\n" +
		"300,csv-protected,third,2024-01-15\n" +
		"300,csv-protected,fourth,2024-01-15\n"

	unauthorized := request(
		http.MethodPost,
		"/api/transactions/import.csv",
		"text/csv",
		csvBody,
		"",
	)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status=%d; body=%s",
			unauthorized.Code, unauthorized.Body.String())
	}

	before, err := svc.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("list before import: %v", err)
	}
	if len(before) != 0 {
		t.Fatalf("unauthorized request changed storage: %+v", before)
	}

	budget := request(
		http.MethodPost,
		"/api/budgets",
		"application/json",
		`{"category":"csv-protected","limit":1000}`,
		token,
	)
	if budget.Code != http.StatusCreated {
		t.Fatalf("create budget status=%d; body=%s",
			budget.Code, budget.Body.String())
	}

	imported := request(
		http.MethodPost,
		"/api/transactions/import.csv",
		"text/csv; charset=utf-8",
		csvBody,
		token,
	)
	if imported.Code != http.StatusOK {
		t.Fatalf("import status=%d; body=%s",
			imported.Code, imported.Body.String())
	}

	var result service.CSVImportResult
	if err := json.Unmarshal(imported.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode import result: %v", err)
	}

	if result.Total != 4 || result.Created != 3 ||
		result.Rejected != 1 || result.Unprocessed != 0 ||
		len(result.Errors) != 1 || result.Errors[0].Row != 5 {
		t.Fatalf("unexpected import result: %+v", result)
	}

	stored, err := svc.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("list stored transactions: %v", err)
	}
	if len(stored) != 3 {
		t.Fatalf("stored count=%d, want 3", len(stored))
	}

	expected := map[string]bool{
		"first": true, "second": true, "third": true,
	}
	var total float64

	for _, tx := range stored {
		if tx.ID <= 0 || tx.Amount != 300 ||
			tx.Category != "csv-protected" ||
			tx.Date.Format("2006-01-02") != "2024-01-15" ||
			!expected[tx.Description] {
			t.Fatalf("unexpected stored transaction: %+v", tx)
		}
		delete(expected, tx.Description)
		total += tx.Amount
	}

	if total != 900 || len(expected) != 0 {
		t.Fatalf("unexpected stored data: total=%v, missing=%v",
			total, expected)
	}

	report := request(
		http.MethodGet,
		"/api/reports/summary?from=2024-01-01&to=2024-01-31",
		"",
		"",
		token,
	)
	if report.Code != http.StatusOK {
		t.Fatalf("report status=%d; body=%s",
			report.Code, report.Body.String())
	}

	var summary struct {
		Total float64 `json:"total"`
	}
	if err := json.Unmarshal(report.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if summary.Total != 900 {
		t.Fatalf("HTTP report total=%v, want 900; body=%s",
			summary.Total, report.Body.String())
	}
}
