package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ledger/service"
)

type csvImportStub struct {
	service.Service
	add func(context.Context, service.Transaction) (service.Transaction, error)
}

func (s *csvImportStub) AddTransaction(
	ctx context.Context,
	tx service.Transaction,
) (service.Transaction, error) {
	return s.add(ctx, tx)
}

func TestImportTransactionsCSVHTTP(t *testing.T) {
	const header = "amount,category,description,date\n"

	tests := []struct {
		name        string
		contentType string
		body        string
		status      int
		total       int
		created     int
		rejected    int
		calls       int
	}{
		{
			name:        "valid",
			contentType: "text/csv; charset=utf-8",
			body:        header + "100,food,lunch,2026-11-23\n",
			status:      http.StatusOK,
			total:       1,
			created:     1,
			calls:       1,
		},
		{
			name:        "mixed",
			contentType: "text/csv",
			body: header +
				"100,food,lunch,2026-11-23\n" +
				"-1,food,invalid,2026-11-23\n" +
				"800,food,budget,2026-11-23\n",
			status:   http.StatusOK,
			total:    3,
			created:  1,
			rejected: 2,
			calls:    2,
		},
		{
			name:        "all invalid",
			contentType: "text/csv",
			body:        header + "0,food,invalid,2026-11-23\n",
			status:      http.StatusOK,
			total:       1,
			rejected:    1,
		},
		{
			name:        "bad header",
			contentType: "text/csv",
			body:        "wrong,header\n",
			status:      http.StatusBadRequest,
		},
		{
			name:        "broken structure after valid row",
			contentType: "text/csv",
			body: header +
				"100,food,lunch,2026-11-23\n" +
				"200,food\n",
			status: http.StatusBadRequest,
		},
		{
			name:        "wrong content type",
			contentType: "application/json",
			body:        header + "100,food,lunch,2026-11-23\n",
			status:      http.StatusUnsupportedMediaType,
		},
		{
			name:        "unsupported charset",
			contentType: "text/csv; charset=windows-1251",
			body:        header,
			status:      http.StatusUnsupportedMediaType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			stub := &csvImportStub{
				add: func(
					_ context.Context,
					tx service.Transaction,
				) (service.Transaction, error) {
					calls++
					if tx.Amount == 800 {
						return service.Transaction{}, service.ErrBudgetExceeded
					}
					return tx, nil
				},
			}

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/transactions/import.csv",
				strings.NewReader(tt.body),
			)
			req.Header.Set("Content-Type", tt.contentType)
			rec := httptest.NewRecorder()

			New(stub).Routes().ServeHTTP(rec, req)

			if rec.Code != tt.status {
				t.Fatalf("status=%d, want %d; body=%s",
					rec.Code, tt.status, rec.Body.String())
			}
			if calls != tt.calls {
				t.Fatalf("calls=%d, want %d", calls, tt.calls)
			}

			if tt.status == http.StatusOK {
				var result service.CSVImportResult
				if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Total != tt.total ||
					result.Created != tt.created ||
					result.Rejected != tt.rejected ||
					result.Unprocessed != 0 {
					t.Fatalf("unexpected result: %+v", result)
				}
				if len(result.Errors) != tt.rejected {
					t.Fatalf("unexpected errors: %+v", result.Errors)
				}
			}
		})
	}
}

func TestImportTransactionsCSVHTTPLimit(t *testing.T) {
	for _, unknownLength := range []bool{false, true} {
		name := "known length"
		if unknownLength {
			name = "unknown length"
		}

		t.Run(name, func(t *testing.T) {
			stub := &csvImportStub{
				add: func(
					context.Context,
					service.Transaction,
				) (service.Transaction, error) {
					t.Error("oversized body must not reach storage")
					return service.Transaction{}, nil
				},
			}

			body := "amount,category,description,date\n100,food," +
				strings.Repeat("x", int(maxCSVImportBytes)) +
				",2026-11-23\n"

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/transactions/import.csv",
				strings.NewReader(body),
			)
			req.Header.Set("Content-Type", "text/csv")
			if unknownLength {
				req.ContentLength = -1
			}

			rec := httptest.NewRecorder()
			New(stub).Routes().ServeHTTP(rec, req)

			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("status=%d; body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestImportTransactionsCSVHTTPStorageFailure(t *testing.T) {
	calls := 0
	stub := &csvImportStub{
		add: func(
			_ context.Context,
			tx service.Transaction,
		) (service.Transaction, error) {
			calls++
			if calls == 2 {
				return service.Transaction{}, errors.New("private database details")
			}
			return tx, nil
		},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/transactions/import.csv",
		strings.NewReader(
			"amount,category,description,date\n"+
				"100,food,first,2026-11-23\n"+
				"200,food,second,2026-11-23\n"+
				"300,food,third,2026-11-23\n",
		),
	)
	req.Header.Set("Content-Type", "text/csv")
	rec := httptest.NewRecorder()

	New(stub).Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d; body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "private database details") {
		t.Fatal("internal error leaked into response")
	}

	var result csvImportFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || result.Total != 3 ||
		result.Created != 1 || result.Rejected != 0 ||
		result.Unprocessed != 2 || result.Error == "" {
		t.Fatalf("unexpected result: %+v; calls=%d", result, calls)
	}
}
