package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

const shutdownTimeout = 5 * time.Second

// Config is the configuration of the API server.
type Config struct {
	SocketPath string
}

// Service serves the core's Connect API on a Unix socket.
type Service struct {
	cfg           Config
	logger        *slog.Logger
	configService *config.Service

	stopped  chan struct{}
	stopOnce sync.Once
}

// New creates the API service.
func New(
	cfg Config,
	logger *slog.Logger,
	configService *config.Service,
) *Service {
	return &Service{
		cfg:           cfg,
		logger:        logger,
		configService: configService,
		stopped:       make(chan struct{}),
	}
}

// Run serves until Stop is called or ctx ends, then shuts the HTTP server down.
func (s *Service) Run(ctx context.Context) error {
	listener, err := socket.Listen(s.cfg.SocketPath)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	return s.serve(ctx, listener)
}

func (s *Service) serve(ctx context.Context, listener net.Listener) error {
	srv := s.newHTTPServer()

	served := make(chan error, 1)
	go func() {
		served <- srv.Serve(listener)
	}()

	s.logger.InfoContext(ctx, "api server listening", slog.String("socket", s.cfg.SocketPath))

	select {
	case <-s.stopped:
	case <-ctx.Done():
	case err := <-served:
		return fmt.Errorf("serve http: %w", err)
	}

	s.Stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http: %w", errors.Join(err, srv.Close()))
	}

	return nil
}

// Stop starts a graceful shutdown. It is safe to call more than once, and before Run.
func (s *Service) Stop() {
	s.stopOnce.Do(func() { close(s.stopped) })
}

func (s *Service) newHTTPServer() *http.Server {
	server := connect.NewServer()
	inbiev1connect.RegisterCoreServiceHandler(server, coreHandler{})
	inbiev1connect.RegisterConfigServiceHandler(server, configHandler{
		logger:        s.logger,
		configService: s.configService,
	})
	inbiev1connect.RegisterEventServiceHandler(server, eventHandler{
		configService: s.configService,
		stopped:       s.stopped,
	})

	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)

	return &http.Server{
		Handler:           s.withoutStreamDeadlines(mux),
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

// withoutStreamDeadlines lifts the server's read and write timeouts for the event stream,
// which stays open as long as the client wants it. The stream ends when Stop is called.
func (s *Service) withoutStreamDeadlines(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == inbiev1connect.EventServiceStreamEventsProcedure {
			controller := http.NewResponseController(w)
			err := errors.Join(
				controller.SetReadDeadline(time.Time{}),
				controller.SetWriteDeadline(time.Time{}),
			)
			if err != nil {
				s.logger.ErrorContext(r.Context(), "lift stream deadlines", slog.Any("error", err))
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}
