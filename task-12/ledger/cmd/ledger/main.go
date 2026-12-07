package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"ledger/app"
	"ledger/internal/transport/grpcserver"
	pb "ledger/ledger/v1"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	if err := run(); err != nil {
		log.Printf("Ledger stopped with error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	port, err := envPort("LEDGER_GRPC_PORT", "50051")
	if err != nil {
		return err
	}

	shutdownTimeout, err := envDuration(
		"SHUTDOWN_TIMEOUT",
		10*time.Second,
	)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	svc, closeFn, err := app.New(ctx)
	if err != nil {
		return fmt.Errorf("initialize Ledger: %w", err)
	}

	defer func() {
		if err := closeFn(); err != nil {
			log.Printf("Ledger resources close failed: %v", err)
		}
	}()

	address := net.JoinHostPort("0.0.0.0", port)

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()

	server := grpc.NewServer()

	pb.RegisterLedgerServiceServer(
		server,
		grpcserver.New(svc),
	)

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)

	healthServer.SetServingStatus(
		"",
		healthpb.HealthCheckResponse_SERVING,
	)
	healthServer.SetServingStatus(
		pb.LedgerService_ServiceDesc.ServiceName,
		healthpb.HealthCheckResponse_SERVING,
	)

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- server.Serve(listener)
	}()

	log.Printf("Ledger gRPC listening on %s", address)

	select {
	case err := <-serverErrors:
		healthServer.Shutdown()
		server.Stop()

		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("serve gRPC: %w", err)
		}

		return nil

	case <-ctx.Done():
		// Restore default signal behavior:
		// a second Ctrl+C can terminate the process immediately.
		stop()
		log.Println("Ledger graceful shutdown started")
	}

	healthServer.Shutdown()
	gracefulStop(server, shutdownTimeout)

	if err := <-serverErrors; err != nil &&
		!errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("serve gRPC: %w", err)
	}

	log.Println("Ledger stopped")
	return nil
}

func gracefulStop(server *grpc.Server, timeout time.Duration) {
	done := make(chan struct{})

	go func() {
		server.GracefulStop()
		close(done)
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-done:
		log.Println("Ledger active RPCs completed")

	case <-timer.C:
		log.Printf(
			"Ledger shutdown timeout %s exceeded; forcing stop",
			timeout,
		)
		server.Stop()
		<-done
	}
}

func envPort(key, fallback string) (string, error) {
	value := envOrDefault(key, fallback)

	port, err := strconv.Atoi(value)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf(
			"%s must be an integer between 1 and 65535",
			key,
		)
	}

	return strconv.Itoa(port), nil
}

func envDuration(
	key string,
	fallback time.Duration,
) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf(
			"%s must be a positive duration, for example 10s",
			key,
		)
	}

	return duration, nil
}

func envOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	return value
}
