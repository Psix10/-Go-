package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"gateway/internal/api"
	"gateway/internal/ledgerclient"

	"ledger/service"
)

func main() {
	if err := run(); err != nil {
		log.Printf("Gateway stopped with error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	timeouts, err := loadTimeouts()
	if err != nil {
		return err
	}

	address := envOrDefault("HTTP_ADDR", ":8080")
	ledgerAddress := envOrDefault("LEDGER_ADDR", "localhost:50051")

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	client, err := ledgerclient.New(ledgerAddress)
	if err != nil {
		return fmt.Errorf("initialize Ledger client: %w", err)
	}

	defer func() {
		if err := client.Close(); err != nil {
			log.Printf("Ledger client close failed: %v", err)
		}
	}()

	startupCtx, cancel := context.WithTimeout(
		ctx,
		timeouts["LEDGER_CONNECT_TIMEOUT"],
	)
	err = client.Ready(startupCtx)
	cancel()

	if err != nil {
		return fmt.Errorf(
			"Ledger %s is not ready: %w",
			ledgerAddress,
			err,
		)
	}

	log.Printf("Gateway connected to Ledger at %s", ledgerAddress)

	var stopping atomic.Bool

	handler := newGatewayHandlerWithTimeout(
		client,
		timeouts["REQUEST_TIMEOUT"],
	)

	server := &http.Server{
		Addr: address,
		Handler: withReadiness(
			handler,
			client,
			&stopping,
			timeouts["READY_TIMEOUT"],
		),
		ReadHeaderTimeout: timeouts["HTTP_READ_HEADER_TIMEOUT"],
		ReadTimeout:       timeouts["HTTP_READ_TIMEOUT"],
		WriteTimeout:      timeouts["HTTP_WRITE_TIMEOUT"],
		IdleTimeout:       timeouts["HTTP_IDLE_TIMEOUT"],
	}

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	log.Printf("Gateway HTTP listening on %s", address)

	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("Gateway HTTP server failed: %w", err)
		}
		return nil

	case <-ctx.Done():
		stop()
		stopping.Store(true)
		log.Println("Gateway shutdown started")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		timeouts["SHUTDOWN_TIMEOUT"],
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

	log.Println("Gateway stopped")
	return nil
}

func newGatewayHandler(svc service.Service) http.Handler {
	return newGatewayHandlerWithTimeout(
		svc,
		api.DefaultRequestTimeout,
	)
}

func newGatewayHandlerWithTimeout(
	svc service.Service,
	timeout time.Duration,
) http.Handler {
	routes := api.New(svc).RoutesWithTimeout(timeout)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		routes.ServeHTTP(w, r)
		log.Printf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

type readinessChecker interface {
	Ready(context.Context) error
}

func withReadiness(
	next http.Handler,
	checker readinessChecker,
	stopping *atomic.Bool,
	timeout time.Duration,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		if stopping.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("{\"status\":\"stopping\"}\n"))
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		if err := checker.Ready(ctx); err != nil {
			log.Printf("Gateway readiness check failed: %v", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("{\"status\":\"not ready\"}\n"))
			return
		}

		if stopping.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("{\"status\":\"stopping\"}\n"))
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{\"status\":\"ready\"}\n"))
	})

	mux.Handle("/", next)

	return mux
}

func loadTimeouts() (map[string]time.Duration, error) {
	timeouts := map[string]time.Duration{
		"LEDGER_CONNECT_TIMEOUT":   5 * time.Second,
		"REQUEST_TIMEOUT":          2 * time.Second,
		"READY_TIMEOUT":            1 * time.Second,
		"SHUTDOWN_TIMEOUT":         10 * time.Second,
		"HTTP_READ_HEADER_TIMEOUT": 5 * time.Second,
		"HTTP_READ_TIMEOUT":        15 * time.Second,
		"HTTP_WRITE_TIMEOUT":       20 * time.Second,
		"HTTP_IDLE_TIMEOUT":        60 * time.Second,
	}

	for key := range timeouts {
		value := os.Getenv(key)
		if value == "" {
			continue
		}

		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return nil, fmt.Errorf(
				"%s must be a positive duration, for example 2s",
				key,
			)
		}

		timeouts[key] = duration
	}

	if timeouts["HTTP_WRITE_TIMEOUT"] <= timeouts["REQUEST_TIMEOUT"] {
		return nil, fmt.Errorf(
			"HTTP_WRITE_TIMEOUT must be greater than REQUEST_TIMEOUT",
		)
	}

	return timeouts, nil
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	return value
}
