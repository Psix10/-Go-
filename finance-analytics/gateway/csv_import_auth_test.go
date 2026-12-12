package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gateway/internal/auth"
)

func TestCSVImportRequiresAuthentication(t *testing.T) {
	tokens, err := auth.NewTokenManager(
		strings.Repeat("x", 64),
		time.Hour,
	)
	if err != nil {
		t.Fatal(err)
	}

	handler := newProtectedHandler(nil, http.NotFoundHandler(), tokens)

	tests := []struct {
		name   string
		header string
	}{
		{name: "missing token"},
		{name: "invalid token", header: "Bearer invalid-token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				"/api/transactions/import.csv",
				strings.NewReader(
					"amount,category,description,date\n"+
						"100,food,lunch,2026-11-23\n",
				),
			)
			req.Header.Set("Content-Type", "text/csv")
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d, want 401; body=%s",
					rec.Code, rec.Body.String())
			}

			if rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("unexpected WWW-Authenticate: %q",
					rec.Header().Get("WWW-Authenticate"))
			}
		})
	}
}
