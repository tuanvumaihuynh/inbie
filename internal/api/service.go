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
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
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
	DeleteSpace(ctx context.Context, params config.DeleteSpaceParams) error
	PutSplit(ctx context.Context, split config.Split) error
	DeleteSplit(ctx context.Context, id string) error
	PutGrant(ctx context.Context, grant config.Grant) error
	DeleteGrant(ctx context.Context, id string) error
}

// AccountService adds, lists and removes the IMAP accounts, and finds their servers.
type AccountService interface {
	ListAccounts(ctx context.Context) ([]account.AccountWithStatus, error)
	AddAccount(ctx context.Context, params account.AddAccountParams) (domain.Account, error)
	RemoveAccount(ctx context.Context, id domain.AccountID) error
	DiscoverServers(ctx context.Context, email string) (domain.MailServers, error)
	UpdateAccountPassword(ctx context.Context, params account.UpdateAccountPasswordParams) (account.AccountWithStatus, error)
	UpdateAccountSignature(ctx context.Context, params account.UpdateAccountSignatureParams) (account.AccountWithStatus, error)
}

// MailService lists, opens, searches and changes the mail.
type MailService interface {
	ListThreads(ctx context.Context, params mail.ListThreadsParams) (mail.ListThreadsResult, error)
	GetThread(ctx context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error)
	SuggestSearch(ctx context.Context, text string) ([]mail.Suggestion, error)
	GetUnreadCounts(ctx context.Context) (mail.UnreadCounts, error)
	ListReceivedAddresses(ctx context.Context, limit int) ([]mail.ReceivedAddress, error)
	SetSeen(ctx context.Context, params mail.SetSeenParams) error
	SetFlagged(ctx context.Context, params mail.SetFlaggedParams) error
	Archive(ctx context.Context, threadIDs []domain.ThreadID) (domain.Move, error)
	Delete(ctx context.Context, threadIDs []domain.ThreadID) (domain.Move, error)
	Move(ctx context.Context, params mail.MoveParams) (domain.Move, error)
	SetJunk(ctx context.Context, params mail.SetJunkParams) (domain.Move, error)
	Undo(ctx context.Context, move domain.Move) error
	ListMailboxes(ctx context.Context) ([]domain.MailboxSummary, error)
	GetAttachment(ctx context.Context, params mail.GetAttachmentParams) (mail.AttachmentFile, error)
	Send(ctx context.Context, params mail.SendParams) (domain.OutboxMessage, error)
	CancelSend(ctx context.Context, id domain.OutboxID) error
	ListOutbox(ctx context.Context) ([]domain.OutboxMessage, error)
	SaveDraft(ctx context.Context, params mail.SaveDraftParams) (mail.Draft, error)
	GetDraft(ctx context.Context, id domain.MessageID) (mail.Draft, error)
	DeleteDraft(ctx context.Context, id domain.MessageID) error
	AllowRemoteContent(ctx context.Context, id domain.MessageID) error
	TrustSender(ctx context.Context, sender string) (domain.TrustedSender, error)
	ListTrustedSenders(ctx context.Context) ([]domain.TrustedSender, error)
	RemoveTrustedSender(ctx context.Context, sender string) error
}

// SyncService reports how the sync of the accounts goes.
type SyncService interface {
	Subscribe(ctx context.Context) *inbiesync.Subscription
}

// Service serves the core's Connect API on a Unix socket.
type Service struct {
	cfg            Config
	logger         *slog.Logger
	configService  ConfigService
	accountService AccountService
	mailService    MailService
	syncService    SyncService

	stopped  chan struct{}
	stopOnce sync.Once
}

// New creates the API service.
func New(
	cfg Config,
	logger *slog.Logger,
	configService ConfigService,
	accountService AccountService,
	mailService MailService,
	syncService SyncService,
) *Service {
	return &Service{
		cfg:            cfg,
		logger:         logger,
		configService:  configService,
		accountService: accountService,
		mailService:    mailService,
		syncService:    syncService,
		stopped:        make(chan struct{}),
	}
}

// Run serves until Stop is called or ctx ends, then shuts the server down. Event
// streams end when the service stops.
func (s *Service) Run(ctx context.Context) error {
	listener, err := socket.Listen(s.cfg.SocketPath)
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
	inbiev1connect.RegisterAccountServiceHandler(server, accountHandler{
		logger:         s.logger,
		accountService: s.accountService,
	})
	inbiev1connect.RegisterMailServiceHandler(server, mailHandler{
		logger:      s.logger,
		mailService: s.mailService,
	})
	inbiev1connect.RegisterEventServiceHandler(server, eventHandler{
		logger:        s.logger,
		configService: s.configService,
		mailService:   s.mailService,
		syncService:   s.syncService,
		stopped:       s.stopped,
	})

	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)

	return mux
}
