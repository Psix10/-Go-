package main

import (
	"errors"
	"strconv"
	"time"
)

type authConfig struct {
	DatabaseURL         string
	JWTSecret           string
	JWTTTL              time.Duration
	RegistrationEnabled bool
}

func loadAuthConfig(getenv func(string) string) (authConfig, error) {
	cfg := authConfig{
		DatabaseURL: getenv("DATABASE_URL"),
		JWTSecret:   getenv("JWT_SECRET"),
		JWTTTL:      time.Hour,
	}

	if cfg.DatabaseURL == "" {
		return authConfig{}, errors.New("DATABASE_URL must be set")
	}

	if len(cfg.JWTSecret) < 32 {
		return authConfig{}, errors.New(
			"JWT_SECRET must be set and contain at least 32 bytes",
		)
	}

	if raw := getenv("JWT_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl <= 0 {
			return authConfig{}, errors.New(
				"JWT_TTL must be a positive duration such as 1h",
			)
		}

		cfg.JWTTTL = ttl
	}

	if raw := getenv("REGISTRATION_ENABLED"); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return authConfig{}, errors.New(
				"REGISTRATION_ENABLED must be true or false",
			)
		}

		cfg.RegistrationEnabled = enabled
	}

	return cfg, nil
}
