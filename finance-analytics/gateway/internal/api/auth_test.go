package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gateway/internal/auth"
)

func newAuthTestHandler(
	t *testing.T,
	registrationEnabled bool,
) (http.Handler, *auth.TokenManager) {
	t.Helper()

	tokens, err := auth.NewTokenManager(strings.Repeat("s", 32), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	svc := auth.NewService(auth.NewMemoryStore(), tokens)

	return NewAuthHandler(svc, registrationEnabled).Routes(), tokens
}

func authPost(
	handler http.Handler,
	path, body string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func TestAuthRegister(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		body    string
		want    int
	}{
		{"created", true, `{"username":"mikhail","password":"correct-horse"}`, 201},
		{"registration disabled", false, `{"username":"mikhail","password":"correct-horse"}`, 403},
		{"invalid json", true, `{`, 400},
		{"short username", true, `{"username":"ab","password":"correct-horse"}`, 400},
		{"short password", true, `{"username":"mikhail","password":"123"}`, 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler, _ := newAuthTestHandler(t, tc.enabled)

			rec := authPost(handler, "/api/auth/register", tc.body)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}

			if tc.want == http.StatusCreated &&
				strings.Contains(strings.ToLower(rec.Body.String()), "password") {
				t.Fatalf("response leaks password data: %s", rec.Body.String())
			}
		})
	}
}

func TestAuthRegisterDuplicate(t *testing.T) {
	handler, _ := newAuthTestHandler(t, true)
	body := `{"username":"mikhail","password":"correct-horse"}`

	if rec := authPost(handler, "/api/auth/register", body); rec.Code != http.StatusCreated {
		t.Fatalf("first register status = %d", rec.Code)
	}

	rec := authPost(handler, "/api/auth/register", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want 409", rec.Code)
	}
}

func TestAuthLogin(t *testing.T) {
	handler, tokens := newAuthTestHandler(t, true)

	register := authPost(
		handler,
		"/api/auth/register",
		`{"username":"mikhail","password":"correct-horse"}`,
	)
	if register.Code != http.StatusCreated {
		t.Fatalf("register status = %d", register.Code)
	}

	cases := []struct {
		name string
		body string
		want int
	}{
		{"valid", `{"username":"mikhail","password":"correct-horse"}`, 200},
		{"wrong password", `{"username":"mikhail","password":"wrong-password"}`, 401},
		{"unknown user", `{"username":"nobody","password":"correct-horse"}`, 401},
		{"invalid json", `{`, 400},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := authPost(handler, "/api/auth/login", tc.body)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}

			if tc.want != http.StatusOK {
				return
			}

			var response struct {
				Token     string `json:"token"`
				TokenType string `json:"token_type"`
				ExpiresAt string `json:"expires_at"`
			}

			if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
				t.Fatal(err)
			}

			if response.TokenType != "Bearer" || response.ExpiresAt == "" {
				t.Fatalf("unexpected response: %+v", response)
			}

			claims, err := tokens.Parse(response.Token)
			if err != nil || claims.Username != "mikhail" {
				t.Fatalf("invalid issued token: %v, %+v", err, claims)
			}
		})
	}
}
