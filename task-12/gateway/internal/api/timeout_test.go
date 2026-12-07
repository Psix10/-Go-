package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestTimeoutSuccess(t *testing.T) {
	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true

		deadline, ok := r.Context().Deadline()
		if !ok {
			t.Fatal("request context has no deadline")
		}

		remaining := time.Until(deadline)
		if remaining <= 0 || remaining > time.Second {
			t.Fatalf("unexpected remaining timeout: %v", remaining)
		}

		writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)

	RequestTimeout(time.Second, next).ServeHTTP(recorder, request)

	if !called {
		t.Fatal("next handler was not called")
	}

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}

func TestRequestTimeoutDeadline(t *testing.T) {
	finished := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()

		if err := r.Context().Err(); err != context.DeadlineExceeded {
			t.Errorf("context error = %v, want deadline exceeded", err)
		}

		finished = true
		writeServiceError(w, "test operation", r.Context().Err())
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/reports/summary", nil)

	RequestTimeout(10*time.Millisecond, next).ServeHTTP(recorder, request)

	if !finished {
		t.Fatal("handler did not finish")
	}

	assertTimeoutResponse(t, recorder)
}

func TestRequestTimeoutParentCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/budgets", nil).
		WithContext(ctx)

	RequestTimeout(time.Second, next).ServeHTTP(recorder, request)

	if called {
		t.Fatal("handler must not run with an already canceled context")
	}

	assertTimeoutResponse(t, recorder)
}

func TestWriteServiceErrorCanceled(t *testing.T) {
	recorder := httptest.NewRecorder()

	writeServiceError(recorder, "test operation", context.Canceled)

	assertTimeoutResponse(t, recorder)
}

func assertTimeoutResponse(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()

	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf(
			"status = %d, want 504; body = %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body["error"] != "request canceled or timed out" {
		t.Fatalf("unexpected error response: %#v", body)
	}
}
