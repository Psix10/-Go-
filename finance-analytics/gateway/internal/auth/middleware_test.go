package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiddleware(t *testing.T) {
	manager := newTestManager(t)

	valid, _, err := manager.Issue(7, "mikhail")
	if err != nil {
		t.Fatal(err)
	}

	var got Claims

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = ClaimsFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})

	handler := Middleware(manager, "/ping")(next)

	cases := []struct {
		name   string
		path   string
		header string
		want   int
	}{
		{"public path without token", "/ping", "", http.StatusNoContent},
		{"missing header", "/api/budgets", "", http.StatusUnauthorized},
		{"wrong scheme", "/api/budgets", "Basic " + valid, http.StatusUnauthorized},
		{"token without scheme", "/api/budgets", valid, http.StatusUnauthorized},
		{"invalid token", "/api/budgets", "Bearer garbage", http.StatusUnauthorized},
		{"valid token", "/api/budgets", "Bearer " + valid, http.StatusNoContent},
		{"lowercase scheme", "/api/budgets", "bearer " + valid, http.StatusNoContent},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got = Claims{}

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}

			if tc.want == http.StatusUnauthorized {
				if !strings.Contains(rec.Body.String(), `"error":"unauthorized"`) {
					t.Fatalf("unexpected body: %s", rec.Body.String())
				}
				if rec.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Fatal("missing WWW-Authenticate header")
				}
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)
	req.Header.Set("Authorization", "Bearer "+valid)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if got.UserID != 7 || got.Username != "mikhail" {
		t.Fatalf("claims were not passed to handler: %+v", got)
	}
}
