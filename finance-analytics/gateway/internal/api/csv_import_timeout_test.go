package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ledger/service"
)

func TestImportRouteUsesCSVImportTimeout(t *testing.T) {
	var deadline time.Time
	var hasDeadline bool

	stub := &csvImportStub{
		add: func(ctx context.Context, tx service.Transaction) (service.Transaction, error) {
			deadline, hasDeadline = ctx.Deadline()
			return tx, nil
		},
	}

	body := "amount,category,description,date\n100,food,lunch,2026-11-23\n"
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/transactions/import.csv",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "text/csv; charset=utf-8")

	started := time.Now()
	recorder := httptest.NewRecorder()
	New(stub).Routes().ServeHTTP(recorder, request)
	finished := time.Now()

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	if !hasDeadline {
		t.Fatal("import handler context has no deadline")
	}

	lowest := started.Add(CSVImportTimeout)
	highest := finished.Add(CSVImportTimeout)

	if deadline.Before(lowest) || deadline.After(highest) {
		t.Fatalf("import deadline = %v, want between %v and %v", deadline, lowest, highest)
	}
	if deadline.Sub(started) <= DefaultRequestTimeout {
		t.Fatalf("import deadline is not longer than %v", DefaultRequestTimeout)
	}
}
