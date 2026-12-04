package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

// Config is the configuration of the API server.
type Config struct {
	SocketPath string
}

// ConfigService is what the API needs from the config service.
type ConfigService interface {
	Path() string
	Current() (config.Config, []config.Problem)
	Subscribe(ctx context.Context) <-chan config.Loaded
	PutSpace(ctx context.Context, space config.Space) error
	DeleteSpace(ctx context.Context, id string) error
	PutSplit(ctx context.Context, split config.Split) error
	DeleteSplit(ctx context.Context, id string) error
	PutGrant(ctx context.Context, grant config.Grant) error
	DeleteGrant(ctx context.Context, id string) error
}

// Service serves the core's Connect API on a Unix socket.
type Service struct {
	cfg           Config
	logger        *slog.Logger
	configService ConfigService

	stopped  chan struct{}
	stopOnce sync.Once
}

// New creates the API service.
func New(
	cfg Config,
	logger *slog.Logger,
	configService ConfigService,
) *Service {
	return &Service{
		cfg:           cfg,
		logger:        logger,
		configService: configService,
		stopped:       make(chan struct{}),
	}
}

// Run serves until Stop is called or ctx ends, then shuts the server down. Event
// streams end when the service stops. It holds the socket's lock until it returns, and
// fails with socket.ErrCoreRunning when another core holds it.
func (s *Service) Run(ctx context.Context) error {
	lock, err := socket.Acquire(s.cfg.SocketPath)
	if err != nil {
		return fmt.Errorf("acquire socket: %w", err)
	}
	defer lock.Close()

	listener, err := lock.Listen()
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	stopWithCtx := context.AfterFunc(ctx, s.Stop)
	defer stopWithCtx()

	s.logger.InfoContext(ctx, "api server listening", slog.String("socket", s.cfg.SocketPath))

	if err := socket.Serve(ctx, listener, s.newHandler(), s.stopped); err != nil {
		return fmt.Errorf("serve api: %w", err)
	}

	return nil
}

// Stop starts a graceful shutdown. It is safe to call more than once, and before Run.
func (s *Service) Stop() {
	s.stopOnce.Do(func() { close(s.stopped) })
}

func (s *Service) newHandler() http.Handler {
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

	return mux
}
