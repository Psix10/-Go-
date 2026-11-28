package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"ledger/service"
)

type bulkServiceStub struct {
	service.Service

	importFn func(
		context.Context,
		[]service.BulkTransactionInput,
		int,
	) (service.BulkImportSummary, error)
}

func (s *bulkServiceStub) ImportTransactions(
	ctx context.Context,
	items []service.BulkTransactionInput,
	workers int,
) (service.BulkImportSummary, error) {
	return s.importFn(ctx, items, workers)
}

func TestBulkHTTPPartialSuccess(t *testing.T) {
	for _, query := range []string{"", "?workers=2"} {
		t.Run("query="+query, func(t *testing.T) {
			called := false

			want := service.BulkImportSummary{
				Accepted: 1,
				Rejected: 1,
				Errors: []service.BulkImportError{
					{Index: 1, Error: "invalid date"},
				},
			}

			stub := &bulkServiceStub{
				importFn: func(
					ctx context.Context,
					items []service.BulkTransactionInput,
					workers int,
				) (service.BulkImportSummary, error) {
					called = true

					if _, ok := ctx.Deadline(); !ok {
						t.Error("import context has no deadline")
					}

					wantWorkers := service.DefaultBulkWorkers
					if query != "" {
						wantWorkers = 2
					}
					if workers != wantWorkers {
						t.Errorf("workers = %d, want %d", workers, wantWorkers)
					}

					if len(items) != 2 {
						t.Fatalf("items = %d, want 2", len(items))
					}

					if items[0].Amount != 10 ||
						items[0].Category != "food" ||
						items[0].Description != "test" ||
						items[0].Date != "2043-01-15" {
						t.Errorf("unexpected first item: %+v", items[0])
					}

					if items[1].Date != "bad-date" {
						t.Errorf("date was changed: %+v", items[1])
					}

					return want, nil
				},
			}

			body := `[
				{"amount":10,"category":"food","description":"test","date":"2043-01-15"},
				{"amount":20,"category":"books","date":"bad-date"}
			]`

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/transactions/bulk"+query,
				strings.NewReader(body),
			)
			recorder := httptest.NewRecorder()

			New(stub).Routes().ServeHTTP(recorder, request)

			if !called {
				t.Fatal("import was not called")
			}
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body)
			}

			var got service.BulkImportSummary
			if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("summary = %+v, want %+v", got, want)
			}
		})
	}
}

func TestBulkHTTPBadRequest(t *testing.T) {
	tests := []struct {
		name  string
		query string
		body  string
	}{
		{name: "empty body", body: ""},
		{name: "object", body: `{}`},
		{name: "null", body: `null`},
		{name: "broken JSON", body: `[`},
		{name: "wrong amount type", body: `[{"amount":"abc"}]`},
		{name: "second JSON value", body: `[] []`},
		{name: "trailing garbage", body: `[] invalid`},
		{name: "zero workers", query: "?workers=0", body: `[]`},
		{name: "negative workers", query: "?workers=-1", body: `[]`},
		{name: "too many workers", query: "?workers=33", body: `[]`},
		{name: "text workers", query: "?workers=abc", body: `[]`},
		{name: "empty workers", query: "?workers=", body: `[]`},
		{name: "duplicate workers", query: "?workers=2&workers=3", body: `[]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			stub := &bulkServiceStub{
				importFn: func(
					context.Context,
					[]service.BulkTransactionInput,
					int,
				) (service.BulkImportSummary, error) {
					called = true
					return service.BulkImportSummary{}, nil
				},
			}

			request := httptest.NewRequest(
				http.MethodPost,
				"/api/transactions/bulk"+tt.query,
				strings.NewReader(tt.body),
			)
			recorder := httptest.NewRecorder()

			New(stub).Routes().ServeHTTP(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body)
			}
			if called {
				t.Fatal("invalid request must not call import")
			}

			var body map[string]string
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body["error"] == "" {
				t.Fatal("error message is empty")
			}
		})
	}
}

func TestBulkHTTPTimeoutWithPartialSummary(t *testing.T) {
	want := service.BulkImportSummary{
		Accepted: 1,
		Rejected: 0,
		Errors:   make([]service.BulkImportError, 0),
	}

	finished := false

	stub := &bulkServiceStub{
		importFn: func(
			ctx context.Context,
			_ []service.BulkTransactionInput,
			_ int,
		) (service.BulkImportSummary, error) {
			<-ctx.Done()
			finished = true
			return want, ctx.Err()
		},
	}

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/transactions/bulk",
		strings.NewReader(`[
			{"amount":10,"category":"food","date":"2043-01-15"},
			{"amount":20,"category":"books","date":"2043-01-15"}
		]`),
	)
	recorder := httptest.NewRecorder()

	handler := RequestTimeout(20*time.Millisecond, New(stub).Routes())
	handler.ServeHTTP(recorder, request)

	if !finished {
		t.Fatal("import did not finish")
	}
	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body)
	}

	var response struct {
		Error   string                    `json:"error"`
		Summary service.BulkImportSummary `json:"summary"`
	}

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Error != "request canceled or timed out" {
		t.Fatalf("unexpected error: %q", response.Error)
	}
	if !reflect.DeepEqual(response.Summary, want) {
		t.Fatalf("summary = %+v, want %+v", response.Summary, want)
	}
}
