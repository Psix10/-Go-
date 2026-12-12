package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"ledger/service"
)

type exportServiceStub struct {
	serviceStub
	transactions []service.Transaction
}

func (s *exportServiceStub) ListTransactions(
	_ context.Context,
) ([]service.Transaction, error) {
	s.called = "ListTransactions"
	return s.transactions, s.err
}

func TestExportTransactionsCSV(t *testing.T) {
	date := time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC)

	header := []string{
		"id", "amount", "category", "description", "date",
	}

	tests := []struct {
		name         string
		transactions []service.Transaction
		serviceErr   error
		wantStatus   int
		wantRecords  [][]string
		wantError    string
	}{
		{
			name:       "empty export",
			wantStatus: http.StatusOK,
			wantRecords: [][]string{
				header,
			},
		},
		{
			name: "single transaction",
			transactions: []service.Transaction{
				{
					ID:          1,
					Amount:      300,
					Category:    "food",
					Description: "Lunch",
					Date:        date,
				},
			},
			wantStatus: http.StatusOK,
			wantRecords: [][]string{
				header,
				{"1", "300.00", "food", "Lunch", "2026-11-17"},
			},
		},
		{
			name: "commas quotes newline and unicode",
			transactions: []service.Transaction{
				{
					ID:          2,
					Amount:      12.50,
					Category:    "Еда, кафе",
					Description: "Кофе \"большой\"\nи десерт",
					Date:        date,
				},
			},
			wantStatus: http.StatusOK,
			wantRecords: [][]string{
				header,
				{
					"2",
					"12.50",
					"Еда, кафе",
					"Кофе \"большой\"\nи десерт",
					"2026-11-17",
				},
			},
		},
		{
			name: "formula-like text",
			transactions: []service.Transaction{
				{
					ID:          3,
					Amount:      10,
					Category:    "=1+1",
					Description: "  @SUM(1,2)",
					Date:        date,
				},
			},
			wantStatus: http.StatusOK,
			wantRecords: [][]string{
				header,
				{
					"3",
					"10.00",
					"'=1+1",
					"'  @SUM(1,2)",
					"2026-11-17",
				},
			},
		},
		{
			name:       "ledger error",
			serviceErr: errors.New("private storage details"),
			wantStatus: http.StatusInternalServerError,
			wantError:  "internal server error",
		},
		{
			name:       "ledger deadline exceeded",
			serviceErr: context.DeadlineExceeded,
			wantStatus: http.StatusGatewayTimeout,
			wantError:  "request canceled or timed out",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &exportServiceStub{
				serviceStub: serviceStub{
					err: tt.serviceErr,
				},
				transactions: tt.transactions,
			}

			handler := newGatewayHandler(svc)

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/transactions/export.csv",
				nil,
			)

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"status = %d, want %d; body=%s",
					recorder.Code,
					tt.wantStatus,
					recorder.Body.String(),
				)
			}

			if svc.called != "ListTransactions" {
				t.Fatalf("unexpected service call: %q", svc.called)
			}

			if tt.wantStatus != http.StatusOK {
				if got := recorder.Header().Get("Content-Type"); got !=
					"application/json; charset=utf-8" {
					t.Errorf("unexpected error Content-Type: %q", got)
				}

				if got := recorder.Header().Get("Content-Disposition"); got != "" {
					t.Errorf("error response must not be an attachment: %q", got)
				}

				var body map[string]string

				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode error response: %v", err)
				}

				if body["error"] != tt.wantError {
					t.Errorf("error = %q, want %q", body["error"], tt.wantError)
				}

				return
			}

			if got := recorder.Header().Get("Content-Type"); got !=
				"text/csv; charset=utf-8" {
				t.Errorf("unexpected CSV Content-Type: %q", got)
			}

			if got := recorder.Header().Get("Content-Disposition"); got !=
				`attachment; filename="transactions.csv"` {
				t.Errorf("unexpected Content-Disposition: %q", got)
			}

			if got := recorder.Header().Get("X-Content-Type-Options"); got !=
				"nosniff" {
				t.Errorf("unexpected X-Content-Type-Options: %q", got)
			}

			records, err := csv.NewReader(recorder.Body).ReadAll()
			if err != nil {
				t.Fatalf("invalid CSV: %v", err)
			}

			if !reflect.DeepEqual(records, tt.wantRecords) {
				t.Errorf(
					"records = %#v, want %#v",
					records,
					tt.wantRecords,
				)
			}
		})
	}
}
