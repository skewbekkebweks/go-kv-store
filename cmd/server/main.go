package main

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/skewbekkebweks/go-kv-store/internal/httpapi"
	"github.com/skewbekkebweks/go-kv-store/internal/kv"
)

func main() {
	store := kv.NewStore()

	ctx, cancel := context.WithCancel(context.Background())

	var wg sync.WaitGroup

	wg.Go(func() { store.RunCleanup(ctx, time.Second) })

	handler := httpapi.New(store)
	err := http.ListenAndServe(":8080", handler)

	cancel()
	wg.Wait()

	if err != nil {
		log.Fatalf("HTTP server failed: %v", err)
	}
}
