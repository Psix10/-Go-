package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func newTestAuthService(t *testing.T) *Service {
	t.Helper()
	return NewService(NewMemoryStore(), newTestManager(t))
}

func TestRegisterValidation(t *testing.T) {
	cases := []struct {
		name     string
		username string
		password string
		wantErr  bool
	}{
		{"valid", "mikhail", "correct-horse", false},
		{"short username", "ab", "correct-horse", true},
		{"long username", strings.Repeat("a", 51), "correct-horse", true},
		{"short password", "mikhail", "1234567", true},
		{"long password", "mikhail", strings.Repeat("p", 73), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestAuthService(t)

			_, err := svc.Register(context.Background(), tc.username, tc.password)

			var validationErr *ValidationError

			if tc.wantErr {
				if !errors.As(err, &validationErr) {
					t.Fatalf("expected ValidationError, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRegisterStoresHashNotPassword(t *testing.T) {
	svc := newTestAuthService(t)

	user, err := svc.Register(context.Background(), "mikhail", "correct-horse")
	if err != nil {
		t.Fatal(err)
	}

	if user.PasswordHash == "correct-horse" {
		t.Fatal("password stored in plain text")
	}

	if bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte("correct-horse"),
	) != nil {
		t.Fatal("stored hash does not match the password")
	}
}

func TestRegisterDuplicate(t *testing.T) {
	svc := newTestAuthService(t)

	if _, err := svc.Register(context.Background(), "mikhail", "correct-horse"); err != nil {
		t.Fatal(err)
	}

	_, err := svc.Register(context.Background(), "mikhail", "another-password")
	if !errors.Is(err, ErrUserExists) {
		t.Fatalf("expected ErrUserExists, got %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc := newTestAuthService(t)

	if _, err := svc.Register(context.Background(), "mikhail", "correct-horse"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		username string
		password string
		wantErr  bool
	}{
		{"valid credentials", "mikhail", "correct-horse", false},
		{"wrong password", "mikhail", "wrong-password", true},
		{"unknown user", "nobody", "correct-horse", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token, _, err := svc.Login(context.Background(), tc.username, tc.password)

			if tc.wantErr {
				if !errors.Is(err, ErrInvalidCredentials) {
					t.Fatalf("expected ErrInvalidCredentials, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("login failed: %v", err)
			}

			claims, err := svc.tokens.Parse(token)
			if err != nil {
				t.Fatalf("issued token is invalid: %v", err)
			}

			if claims.Username != "mikhail" {
				t.Fatalf("unexpected claims: %+v", claims)
			}
		})
	}
}
