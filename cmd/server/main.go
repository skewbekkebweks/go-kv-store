package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/skewbekkebweks/go-kv-store/internal/app"
	"github.com/skewbekkebweks/go-kv-store/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()
	cfg := config.Default()

	err := app.Run(ctx, cfg)
	if err != nil {
		log.Fatalf("error: %v", err)
	}
}
