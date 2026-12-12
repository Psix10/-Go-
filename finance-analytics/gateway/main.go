package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"gateway/internal/api"
	"gateway/internal/auth"

	"ledger/service"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const serverAddress = ":8080"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := loadAuthConfig(os.Getenv)
	if err != nil {
		return fmt.Errorf("auth configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)
	defer stop()

	svc, closeFn, err := openLedger(ctx)
	if err != nil {
		return fmt.Errorf("Ledger gRPC client initialization failed: %w", err)
	}

	defer func() {
		if err := closeFn(); err != nil {
			log.Printf("Ledger gRPC connection close failed: %v", err)
		}
	}()

	authDB, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open auth database: %w", err)
	}

	defer func() {
		if err := authDB.Close(); err != nil {
			log.Printf("Auth database close failed: %v", err)
		}
	}()

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	err = authDB.PingContext(pingCtx)
	cancelPing()

	if err != nil {
		return fmt.Errorf("ping auth database: %w", err)
	}

	tokens, err := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return fmt.Errorf("token manager: %w", err)
	}

	authService := auth.NewService(
		auth.NewPgStore(authDB),
		tokens,
	)

	authRoutes := api.NewAuthHandler(
		authService,
		cfg.RegistrationEnabled,
	).Routes()

	address := os.Getenv("GATEWAY_ADDR")
	if address == "" {
		address = serverAddress
	}

	server := &http.Server{
		Addr:              address,
		Handler:           newProtectedHandler(svc, authRoutes, tokens),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	log.Printf("Gateway HTTP server starting on %s", address)

	if !cfg.RegistrationEnabled {
		log.Println("user registration is disabled")
	}

	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("Gateway HTTP server failed: %w", err)
		}
		return nil

	case <-ctx.Done():
		stop()
		log.Println("Gateway shutdown started")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return fmt.Errorf("Gateway shutdown failed: %w", err)
	}

	if err := <-serverErrors; err != nil &&
		!errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("Gateway HTTP server failed: %w", err)
	}

	return nil
}

func withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		next.ServeHTTP(w, r)

		log.Printf(
			"%s %s %v",
			r.Method,
			r.URL.Path,
			time.Since(start),
		)
	})
}

func newGatewayHandler(svc service.Service) http.Handler {
	return withRequestLog(api.New(svc).Routes())
}

func newProtectedHandler(
	svc service.Service,
	authRoutes http.Handler,
	tokens *auth.TokenManager,
) http.Handler {
	protected := auth.Middleware(
		tokens,
		"/ping",
	)(api.New(svc).Routes())

	mux := http.NewServeMux()
	mux.Handle("/api/auth/", authRoutes)
	mux.Handle("/", protected)

	return withRequestLog(mux)
}
