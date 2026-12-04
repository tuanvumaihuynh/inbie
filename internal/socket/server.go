package socket

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

const shutdownTimeout = 5 * time.Second

// Serve serves handler on listener until ctx ends or stopped closes. It then stops
// accepting connections, waits up to five seconds for the requests in flight, and closes
// the connections still open. A long-lived request must end on stopped by itself. When
// accepting fails, Serve closes every open connection and returns the error.
//
// Serve returns only after its serving goroutine has returned and listener is closed, so
// the caller may then hand the socket path to another server.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler, stopped <-chan struct{}) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	served := make(chan error, 1)
	go func() {
		served <- srv.Serve(listener)
	}()

	select {
	case <-stopped:
	case <-ctx.Done():
	case err := <-served:
		return fmt.Errorf("serve http: %w", errors.Join(err, srv.Close(), closeListener(listener)))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	shutdownErr := srv.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		shutdownErr = errors.Join(shutdownErr, srv.Close())
	}

	// Shutdown can finish before the goroutine starts serving; Serve then returns at once,
	// closing listener, and waiting for it keeps the listener from closing later.
	if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
		shutdownErr = errors.Join(shutdownErr, err)
	}

	if err := errors.Join(shutdownErr, closeListener(listener)); err != nil {
		return fmt.Errorf("shutdown http: %w", err)
	}

	return nil
}

// closeListener closes listener unless http.Server already has.
func closeListener(listener net.Listener) error {
	if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("close listener: %w", err)
	}

	return nil
}
