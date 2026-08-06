package main

import (
	"log"
	"net/http"

	"github.com/skewbekkebweks/go-kv-store/internal/httpapi"
	"github.com/skewbekkebweks/go-kv-store/internal/kv"
)

func main() {
	store := kv.NewStore()
	handler := httpapi.New(store)
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatalf("HTTP server failed: %v", err)
	}
}
