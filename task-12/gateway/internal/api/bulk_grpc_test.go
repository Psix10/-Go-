package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ledger/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestBulkHTTPRPCAbortWithoutSummary(t *testing.T) {
	for _, code := range []codes.Code{
		codes.DeadlineExceeded,
		codes.Canceled,
	} {
		for _, wrapped := range []bool{false, true} {
			name := fmt.Sprintf("%s/wrapped=%t", code, wrapped)

			t.Run(name, func(t *testing.T) {
				rpcErr := status.Error(code, "private RPC details")
				if wrapped {
					rpcErr = fmt.Errorf("import RPC failed: %w", rpcErr)
				}

				called := false

				stub := &bulkServiceStub{
					importFn: func(
						context.Context,
						[]service.BulkTransactionInput,
						int,
					) (service.BulkImportSummary, error) {
						called = true

						// No authoritative summary was received.
						return service.BulkImportSummary{
							Errors: make([]service.BulkImportError, 0),
						}, rpcErr
					},
				}

				request := httptest.NewRequest(
					http.MethodPost,
					"/api/transactions/bulk",
					strings.NewReader(`[
{
"amount":10,
"category":"food",
"date":"2043-01-15"
}
]`),
				)
				recorder := httptest.NewRecorder()

				New(stub).Routes().ServeHTTP(recorder, request)

				if !called {
					t.Fatal("import was not called")
				}

				if recorder.Code != http.StatusGatewayTimeout {
					t.Fatalf(
						"status = %d, want 504; body = %s",
						recorder.Code,
						recorder.Body.String(),
					)
				}

				var body map[string]json.RawMessage
				if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode response: %v", err)
				}

				var message string
				if err := json.Unmarshal(body["error"], &message); err != nil {
					t.Fatalf("decode error message: %v", err)
				}

				if message != "request canceled or timed out" {
					t.Fatalf("unexpected error message: %q", message)
				}

				for _, field := range []string{
					"summary",
					"accepted",
					"rejected",
				} {
					if _, exists := body[field]; exists {
						t.Errorf(
							"response contains unconfirmed result field %q: %s",
							field,
							recorder.Body.String(),
						)
					}
				}
			})
		}
	}
}
