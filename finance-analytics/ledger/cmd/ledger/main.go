package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ledger/app"
	pb "ledger/gen/ledger/v1"
	"ledger/transport/grpcledger"

	"google.golang.org/grpc"
)

const defaultAddress = "127.0.0.1:50051"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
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
			log.Printf("close Ledger resources: %v", err)
		}
	}()

	address := os.Getenv("LEDGER_GRPC_ADDR")
	if address == "" {
		address = defaultAddress
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	defer listener.Close()

	server := grpc.NewServer()

	pb.RegisterLedgerServiceServer(
		server,
		grpcledger.NewServer(svc),
	)

	serveErrors := make(chan error, 1)

	go func() {
		serveErrors <- server.Serve(listener)
	}()

	log.Printf("Ledger gRPC listening on %s", listener.Addr())

	select {
	case err := <-serveErrors:
		server.Stop()

		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("serve Ledger gRPC: %w", err)
		}

		return nil

	case <-ctx.Done():
		// Restore default signal behavior for a second interrupt.
		stop()
		log.Println("Ledger shutdown started")
	}

	gracefulDone := make(chan struct{})

	go func() {
		server.GracefulStop()
		close(gracefulDone)
	}()

	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()

	select {
	case <-gracefulDone:
		log.Println("Ledger graceful shutdown completed")

	case <-timer.C:
		log.Println("Ledger graceful shutdown timed out; forcing stop")
		server.Stop()
		<-gracefulDone
	}

	if err := <-serveErrors; err != nil &&
		!errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf("stop Ledger gRPC: %w", err)
	}

	return nil
}
