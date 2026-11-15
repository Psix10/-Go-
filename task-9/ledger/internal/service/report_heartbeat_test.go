package service

import (
	"bytes"
	"context"
	"log"
	"testing"
	"time"
)

type heartbeatLogObserver struct {
	tick    chan struct{}
	stopped chan struct{}
}

func (o *heartbeatLogObserver) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("report calculation in progress")) {
		select {
		case o.tick <- struct{}{}:
		default:
		}
	}

	if bytes.Contains(p, []byte("report heartbeat stopped")) {
		select {
		case o.stopped <- struct{}{}:
		default:
		}
	}

	return len(p), nil
}

func TestReportHeartbeatLifecycle(t *testing.T) {
	tests := []struct {
		name   string
		cancel bool
	}{
		{name: "normal completion"},
		{name: "context cancellation", cancel: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			observer := &heartbeatLogObserver{
				tick:    make(chan struct{}, 1),
				stopped: make(chan struct{}, 1),
			}

			previousOutput := log.Writer()
			log.SetOutput(observer)
			defer log.SetOutput(previousOutput)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			stop := startReportHeartbeat(ctx)

			stoppedByTest := false
			defer func() {
				if !stoppedByTest {
					stop()
				}
			}()

			select {
			case <-observer.tick:
			case <-time.After(3 * time.Second):
				t.Fatal("heartbeat did not produce a tick")
			}

			if tt.cancel {
				cancel()

				select {
				case <-observer.stopped:
				case <-time.After(3 * time.Second):
					t.Fatal("heartbeat did not stop after context cancellation")
				}
			}

			stop()
			stoppedByTest = true

			if !tt.cancel {
				select {
				case <-observer.stopped:
				default:
					t.Fatal("heartbeat stop message missing")
				}
			}
		})
	}
}
