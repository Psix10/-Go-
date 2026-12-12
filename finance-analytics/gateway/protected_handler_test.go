package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gateway/internal/api"
	"gateway/internal/auth"

	"ledger/service"
)

type authStubLedger struct{}

func (authStubLedger) SetBudget(context.Context, service.Budget) error {
	return nil
}

func (authStubLedger) ListBudgets(context.Context) ([]service.Budget, error) {
	return []service.Budget{}, nil
}

func (authStubLedger) AddTransaction(
	_ context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	return tx, nil
}

func (authStubLedger) ListTransactions(
	context.Context,
) ([]service.Transaction, error) {
	return []service.Transaction{}, nil
}

func (authStubLedger) GetReportSummary(
	context.Context,
	time.Time,
	time.Time,
) (service.ReportSummary, error) {
	return service.ReportSummary{}, nil
}

func TestProtectedHandler(t *testing.T) {
	tokens, err := auth.NewTokenManager(strings.Repeat("s", 32), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	authService := auth.NewService(auth.NewMemoryStore(), tokens)
	authRoutes := api.NewAuthHandler(authService, true).Routes()
	handler := newProtectedHandler(authStubLedger{}, authRoutes, tokens)

	do := func(method, path, body, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec
	}

	if rec := do(http.MethodGet, "/ping", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("/ping status = %d, want 200", rec.Code)
	}

	protected := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/budgets"},
		{http.MethodPost, "/api/budgets"},
		{http.MethodGet, "/api/transactions"},
		{http.MethodPost, "/api/transactions"},
		{http.MethodGet, "/api/transactions/export.csv"},
		{http.MethodGet, "/api/reports/summary?from=2026-11-01&to=2026-11-30"},
	}

	for _, endpoint := range protected {
		name := endpoint.method + " " + endpoint.path

		t.Run("without token "+name, func(t *testing.T) {
			rec := do(endpoint.method, endpoint.path, "{}", "")
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})

		t.Run("garbage token "+name, func(t *testing.T) {
			rec := do(endpoint.method, endpoint.path, "{}", "garbage")
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
	}

	credentials := `{"username":"mikhail","password":"correct-horse"}`

	if rec := do(http.MethodPost, "/api/auth/register", credentials, ""); rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want 201: %s", rec.Code, rec.Body.String())
	}

	rec := do(http.MethodPost, "/api/auth/login", credentials, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var login struct {
		Token string `json:"token"`
	}

	if err := json.NewDecoder(rec.Body).Decode(&login); err != nil || login.Token == "" {
		t.Fatalf("login response has no token: %v", err)
	}

	allowed := []string{
		"/api/budgets",
		"/api/transactions",
		"/api/reports/summary?from=2026-11-01&to=2026-11-30",
	}

	for _, path := range allowed {
		t.Run("with token GET "+path, func(t *testing.T) {
			rec := do(http.MethodGet, path, "", login.Token)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
		})
	}
}
