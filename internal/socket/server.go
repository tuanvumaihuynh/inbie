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
// the connections still open. A long-lived request must end on stopped by itself.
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
		return fmt.Errorf("serve http: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http: %w", errors.Join(err, srv.Close()))
	}

	return nil
}
