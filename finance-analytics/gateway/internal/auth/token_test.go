package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func newTestManager(t *testing.T) *TokenManager {
	t.Helper()

	manager, err := NewTokenManager(strings.Repeat("s", 32), time.Hour)
	if err != nil {
		t.Fatalf("create token manager: %v", err)
	}

	return manager
}

func TestNewTokenManagerValidation(t *testing.T) {
	cases := []struct {
		name   string
		secret string
		ttl    time.Duration
	}{
		{"short secret", "short", time.Hour},
		{"zero ttl", strings.Repeat("s", 32), 0},
		{"negative ttl", strings.Repeat("s", 32), -time.Minute},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewTokenManager(tc.secret, tc.ttl); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestTokenManagerRoundTrip(t *testing.T) {
	manager := newTestManager(t)

	raw, expiresAt, err := manager.Issue(42, "mikhail")
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	if !expiresAt.After(time.Now()) {
		t.Fatalf("token already expired: %v", expiresAt)
	}

	claims, err := manager.Parse(raw)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}

	if claims.UserID != 42 || claims.Username != "mikhail" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestTokenManagerRejectsInvalidTokens(t *testing.T) {
	manager := newTestManager(t)

	other, err := NewTokenManager(strings.Repeat("x", 32), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	expired := newTestManager(t)
	expired.now = func() time.Time { return time.Now().Add(-2 * time.Hour) }

	valid, _, _ := manager.Issue(1, "user")
	foreign, _, _ := other.Issue(1, "user")
	old, _, _ := expired.Issue(1, "user")

	future := time.Now().Add(time.Hour).Unix()

	noneRaw, err := jwt.NewWithClaims(
		jwt.SigningMethodNone,
		jwt.MapClaims{"sub": "1", "exp": future},
	).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}

	hs512Raw, err := jwt.NewWithClaims(
		jwt.SigningMethodHS512,
		jwt.MapClaims{"sub": "1", "exp": future},
	).SignedString(manager.secret)
	if err != nil {
		t.Fatal(err)
	}

	noSubjectRaw, err := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		jwt.MapClaims{"exp": future},
	).SignedString(manager.secret)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"garbage", "not-a-token"},
		{"wrong secret", foreign},
		{"expired", old},
		{"alg none", noneRaw},
		{"other HMAC algorithm", hs512Raw},
		{"missing subject", noSubjectRaw},
		{"tampered signature", valid + "x"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := manager.Parse(tc.raw); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
