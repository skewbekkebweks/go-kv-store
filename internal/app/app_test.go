package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/skewbekkebweks/go-kv-store/internal/app"
	"github.com/skewbekkebweks/go-kv-store/internal/config"
)

func TestRunStopsOnContextCancellation(t *testing.T) {
	cfg := config.Default()
	cfg.HTTPAddr = "127.0.0.1:0"
	cfg.CleanupInterval = time.Hour
	cfg.ShutdownTimeout = time.Second

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- app.Run(ctx, cfg)
	}()

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("server returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("server didn't stop on context cancellation")
	}
}
