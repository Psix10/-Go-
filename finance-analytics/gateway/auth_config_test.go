package main

import (
	"strings"
	"testing"
	"time"
)

func authEnvFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadAuthConfig(t *testing.T) {
	secret := strings.Repeat("s", 32)

	cases := []struct {
		name         string
		env          map[string]string
		wantErr      bool
		wantTTL      time.Duration
		wantRegister bool
	}{
		{
			name:    "missing database url",
			env:     map[string]string{"JWT_SECRET": secret},
			wantErr: true,
		},
		{
			name:    "missing secret",
			env:     map[string]string{"DATABASE_URL": "postgres://x"},
			wantErr: true,
		},
		{
			name: "short secret",
			env: map[string]string{
				"DATABASE_URL": "postgres://x",
				"JWT_SECRET":   "change_me",
			},
			wantErr: true,
		},
		{
			name: "invalid ttl",
			env: map[string]string{
				"DATABASE_URL": "postgres://x",
				"JWT_SECRET":   secret,
				"JWT_TTL":      "tomorrow",
			},
			wantErr: true,
		},
		{
			name: "negative ttl",
			env: map[string]string{
				"DATABASE_URL": "postgres://x",
				"JWT_SECRET":   secret,
				"JWT_TTL":      "-5m",
			},
			wantErr: true,
		},
		{
			name: "invalid registration flag",
			env: map[string]string{
				"DATABASE_URL":         "postgres://x",
				"JWT_SECRET":           secret,
				"REGISTRATION_ENABLED": "maybe",
			},
			wantErr: true,
		},
		{
			name: "defaults",
			env: map[string]string{
				"DATABASE_URL": "postgres://x",
				"JWT_SECRET":   secret,
			},
			wantTTL:      time.Hour,
			wantRegister: false,
		},
		{
			name: "custom values",
			env: map[string]string{
				"DATABASE_URL":         "postgres://x",
				"JWT_SECRET":           secret,
				"JWT_TTL":              "30m",
				"REGISTRATION_ENABLED": "true",
			},
			wantTTL:      30 * time.Minute,
			wantRegister: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadAuthConfig(authEnvFrom(tc.env))

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if cfg.JWTTTL != tc.wantTTL ||
				cfg.RegistrationEnabled != tc.wantRegister {
				t.Fatalf("unexpected config: %+v", cfg)
			}
		})
	}
}
