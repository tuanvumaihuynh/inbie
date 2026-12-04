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
		return fmt.Errorf("serve http: %w", errors.Join(err, srv.Close()))
	}

	if err := shutdown(srv, served); err != nil {
		return fmt.Errorf("shutdown http: %w", err)
	}

	return nil
}

// shutdown stops srv gracefully and returns once srv.Serve has returned, which closes the
// listener. Shutdown can finish before srv.Serve takes the listener, so it waits for
// served either way. When srv.Serve fails for good during the shutdown, the open
// connections are closed at once rather than waited for.
func shutdown(srv *http.Server, served <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- srv.Shutdown(ctx)
	}()

	var shutdownErr, serveErr error
	select {
	case shutdownErr = <-shutdownDone:
		serveErr = <-served
	case serveErr = <-served:
		if !errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = errors.Join(serveErr, srv.Close())
		}
		shutdownErr = <-shutdownDone
	}

	if shutdownErr != nil {
		shutdownErr = errors.Join(shutdownErr, srv.Close())
	}

	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}

	return errors.Join(shutdownErr, serveErr)
}
