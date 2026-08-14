package app

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/skewbekkebweks/go-kv-store/internal/config"
	"github.com/skewbekkebweks/go-kv-store/internal/httpapi"
	"github.com/skewbekkebweks/go-kv-store/internal/kv"
)

func Run(ctx context.Context, cfg config.Config) error {
	ctx, stop := context.WithCancel(ctx)

	store := kv.NewStore()

	var wg sync.WaitGroup

	wg.Go(func() { store.RunCleanup(ctx, cfg.CleanupInterval) })

	handler := httpapi.New(store)
	server := http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}
	errChan := make(chan error, 1)
	go func() {
		errChan <- server.ListenAndServe()
	}()

	select {
	case err := <-errChan:
		stop()
		wg.Wait()
		if err != nil {
			return err
		}
	case <-ctx.Done():
		stop()
		shutdownCtx, shutdownCancel := context.WithTimeout(
			context.Background(),
			cfg.ShutdownTimeout,
		)

		err := server.Shutdown(shutdownCtx)
		shutdownCancel()
		if err != nil {
			server.Close()
		}

		errServer := <-errChan
		wg.Wait()

		if err != nil {
			return err
		}

		if errServer != nil && !errors.Is(errServer, http.ErrServerClosed) {
			return errServer
		}
	}
	return nil
}
