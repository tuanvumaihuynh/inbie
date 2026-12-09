package sync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

// The defaults of Config.
const (
	DefaultHeaderBatchSize = 500
	DefaultPollInterval    = 3 * time.Minute
	// DefaultBodyLimit keeps up to 2 GiB of message text and HTML, a few years of a busy
	// mailbox.
	DefaultBodyLimit     int64 = 2 << 30
	DefaultMinRetryDelay       = time.Second
	DefaultMaxRetryDelay       = 5 * time.Minute
)

// Config is how the sync paces itself.
type Config struct {
	// HeaderBatchSize is how many headers one fetch and one transaction hold.
	HeaderBatchSize int
	// PollInterval is how often every mailbox is checked, besides the one IDLE watches.
	PollInterval time.Duration
	// BodyLimit is how many bytes of bodies the background fetch keeps across accounts.
	// Opening a thread fetches its bodies past it.
	BodyLimit int64
	// MinRetryDelay and MaxRetryDelay bound the wait before connecting again after an
	// error; the wait doubles after each failure. A refused login or a paused account
	// waits MaxRetryDelay, and a refused keychain waits for RestartAccount.
	MinRetryDelay time.Duration
	MaxRetryDelay time.Duration
	// AttachmentDir keeps the attachments fetched from the servers. It has no key: main
	// puts it in the data directory.
	AttachmentDir string
}

// Validate checks the configuration.
func (c *Config) Validate() error {
	if c.HeaderBatchSize <= 0 {
		return errors.New("header batch size must be greater than 0")
	}

	if c.PollInterval <= 0 {
		return errors.New("poll interval must be greater than 0")
	}

	if c.BodyLimit < 0 {
		return errors.New("body limit must not be negative")
	}

	if c.MinRetryDelay <= 0 || c.MaxRetryDelay < c.MinRetryDelay {
		return errors.New("retry delays must be positive, the maximum at least the minimum")
	}

	if c.AttachmentDir == "" {
		return errors.New("attachment dir is required")
	}

	return nil
}

// AccountStore lists the accounts to sync.
type AccountStore interface {
	ListAccounts(ctx context.Context) ([]domain.Account, error)
	GetAccountByID(ctx context.Context, id domain.AccountID) (domain.Account, error)
}

// MailboxStore keeps the mailboxes and how far each is synced.
type MailboxStore interface {
	ListMailboxesByAccount(ctx context.Context, accountID domain.AccountID) ([]domain.Mailbox, error)
	CreateMailbox(ctx context.Context, mailbox domain.Mailbox) (domain.MailboxID, error)
	UpdateMailbox(ctx context.Context, mailbox domain.Mailbox) error
	ResetMailbox(ctx context.Context, mailbox domain.Mailbox) error
	DeleteMailbox(ctx context.Context, id domain.MailboxID) error
}

// MessageStore keeps the messages, where they live, and their bodies.
type MessageStore interface {
	SaveMailboxMessages(ctx context.Context, mailbox domain.Mailbox, messages []domain.LocatedMessage) ([]domain.ThreadID, error)
	UpdateMessageStates(ctx context.Context, mailboxID domain.MailboxID, states []domain.MessageState) ([]domain.ThreadID, error)
	ListLocationUIDs(ctx context.Context, mailboxID domain.MailboxID) ([]int64, error)
	CountLocations(ctx context.Context, mailboxID domain.MailboxID) (int64, error)
	DeleteLocations(ctx context.Context, mailboxID domain.MailboxID, uids []int64) ([]domain.ThreadID, error)
	DeleteMessagesWithoutLocation(ctx context.Context, accountID domain.AccountID) (domain.DeletedMessages, error)
	CountMessagesWithoutBody(ctx context.Context, accountID domain.AccountID) (int64, error)
	ListMessagesWithoutBody(ctx context.Context, filter domain.MissingBodyFilter) ([]domain.Location, error)
	ListThreadMessagesWithoutBody(ctx context.Context, threadID domain.ThreadID) ([]domain.Location, error)
	ListLocationsWithoutBodyByUIDs(ctx context.Context, mailboxID domain.MailboxID, uids []int64) ([]domain.Location, error)
	ListThreadIDsByUIDs(ctx context.Context, mailboxID domain.MailboxID, uids []int64) (map[int64]domain.ThreadID, error)
	ListThreadIDsByMessageIDs(ctx context.Context, ids []domain.MessageID) ([]domain.ThreadID, error)
	ListDraftUploads(ctx context.Context, accountID domain.AccountID, savedBefore time.Time) ([]domain.DraftUpload, error)
	CompleteDraftUpload(ctx context.Context, uploaded domain.DraftUploaded) ([]domain.ThreadID, error)
	ListDraftRemovals(ctx context.Context, accountID domain.AccountID) ([]domain.DraftRemoval, error)
	DeleteDraftRemoval(ctx context.Context, id int64) error
	ListPendingChanges(ctx context.Context, accountID domain.AccountID) ([]domain.PendingChange, error)
	ListMessageLocations(ctx context.Context, id domain.MessageID) ([]domain.Location, error)
	ListPendingMoveUIDs(ctx context.Context, mailboxID domain.MailboxID) ([]int64, error)
	CompletePendingChange(ctx context.Context, change domain.PendingChange, result domain.ChangeResult) (domain.CompletedChange, error)
	RevertPendingChange(ctx context.Context, change domain.PendingChange) ([]domain.ThreadID, error)
	DropPendingChange(ctx context.Context, change domain.PendingChange) error
	SetMessageAnswered(ctx context.Context, id domain.MessageID) (domain.LocalChange, error)
	GetThreadByID(ctx context.Context, id domain.ThreadID) (domain.Thread, error)
	GetMessageByID(ctx context.Context, id domain.MessageID) (domain.Message, error)
	PutMessageBody(ctx context.Context, body domain.MessageBody) error
	GetMessageBodiesSize(ctx context.Context) (int64, error)
}

// OutboxStore keeps the messages waiting to leave.
type OutboxStore interface {
	ClaimDueOutboxMessage(ctx context.Context, accountID domain.AccountID, now time.Time) (domain.OutboxMessage, error)
	GetNextOutboxSendAt(ctx context.Context, accountID domain.AccountID) (time.Time, error)
	UpdateOutboxAfterError(ctx context.Context, failure domain.OutboxFailure) error
	DeleteOutboxMessage(ctx context.Context, id domain.OutboxID) error
	FailInterruptedSends(ctx context.Context) (bool, error)
}

// SMTPSender sends mail through an SMTP server.
type SMTPSender interface {
	Send(ctx context.Context, params smtp.SendParams) error
}

// Keychain reads the account passwords.
type Keychain interface {
	ReadPassword(account string) (string, error)
}

// IMAPClient is a connection to an account's IMAP server.
type IMAPClient interface {
	Login(ctx context.Context, username, password string) error
	ListMailboxes(ctx context.Context) ([]imap.Mailbox, error)
	SupportsGmail() bool
	SupportsIdle() bool
	ExamineMailbox(ctx context.Context, path string) (imap.MailboxState, error)
	SearchUIDs(ctx context.Context, from uint32) ([]uint32, error)
	SearchMessages(ctx context.Context, query imap.SearchQuery) ([]uint32, error)
	FetchHeaders(ctx context.Context, uids []uint32) ([]imap.MessageHeader, error)
	FetchFlags(ctx context.Context, changedSince uint64) ([]imap.MessageFlags, error)
	FetchStructures(ctx context.Context, uids []uint32) (map[uint32]mime.Part, error)
	FetchParts(ctx context.Context, params imap.FetchPartsParams) (map[uint32][][]byte, error)
	WritePart(ctx context.Context, params imap.WritePartParams) error
	Idle(ctx context.Context, timeout time.Duration) error
	Wake()
	SelectMailbox(ctx context.Context, path string) error
	StoreFlag(ctx context.Context, params imap.StoreFlagParams) error
	StoreGmailLabel(ctx context.Context, params imap.StoreGmailLabelParams) error
	MoveMessages(ctx context.Context, uids []uint32, dest string) (imap.MoveResult, error)
	CreateMailbox(ctx context.Context, path string) error
	AppendMessage(ctx context.Context, params imap.AppendParams) (imap.AppendResult, error)
	SearchMessageID(ctx context.Context, messageID string) ([]uint32, error)
	ExpungeMessages(ctx context.Context, uids []uint32) error
	Logout(ctx context.Context) error
	Close() error
}

// Dialer connects to an IMAP server.
type Dialer interface {
	Dial(ctx context.Context, server imap.Server) (IMAPClient, error)
}

// IMAPDialer is the Dialer of real servers.
type IMAPDialer struct {
	Dialer *imap.Dialer
}

// Dial connects to server.
func (d IMAPDialer) Dial(ctx context.Context, server imap.Server) (IMAPClient, error) {
	client, err := d.Dialer.Dial(ctx, server)
	if err != nil {
		return nil, err
	}

	return client, nil
}

// Service keeps every account's mail in the database: one loop per account syncs the
// headers, sends local writes, and waits in IDLE; another fetches bodies in the
// background; a third sends the account's outbox. It picks up added and removed
// accounts when AccountsChanged is called.
type Service struct {
	cfg          Config
	logger       *slog.Logger
	accountStore AccountStore
	mailboxStore MailboxStore
	messageStore MessageStore
	outboxStore  OutboxStore
	keychain     Keychain
	dialer       Dialer
	smtpSender   SMTPSender

	changed  chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once

	// searchCtx ends when the service stops; server searches run under it.
	searchCtx  context.Context
	stopSearch context.CancelFunc
	searches   sync.WaitGroup

	// bodyBytes is how many bytes of bodies the database holds.
	bodyBytes atomic.Int64

	attachments attachmentCache
	// attachmentFetches holds a value for each attachment being fetched.
	attachmentFetches chan struct{}

	// draftUploadDelay is how long a draft waits after its last save before it goes to
	// the server.
	draftUploadDelay time.Duration

	mu            sync.Mutex
	running       map[domain.AccountID]*accountSync
	statuses      map[domain.AccountID]*accountStatus
	passwordReads map[domain.AccountID]*passwordRead
	subscriptions map[*Subscription]struct{}
	// draftTimers wake an account's loop once its drafts' saves pause.
	draftTimers map[domain.AccountID]*time.Timer
	// cancelSearch stops the server search that runs, nil when none was started.
	cancelSearch context.CancelFunc
}

// New creates the sync service. It does nothing until Run.
func New(
	cfg Config,
	logger *slog.Logger,
	accountStore AccountStore,
	mailboxStore MailboxStore,
	messageStore MessageStore,
	outboxStore OutboxStore,
	keychain Keychain,
	dialer Dialer,
	smtpSender SMTPSender,
) *Service {
	searchCtx, stopSearch := context.WithCancel(context.Background())

	return &Service{
		cfg:          cfg,
		logger:       logger,
		accountStore: accountStore,
		mailboxStore: mailboxStore,
		messageStore: messageStore,
		outboxStore:  outboxStore,
		keychain:     keychain,
		dialer:       dialer,
		smtpSender:   smtpSender,
		changed:      make(chan struct{}, 1),
		stopped:      make(chan struct{}),
		searchCtx:    searchCtx,
		stopSearch:   stopSearch,
		attachments:  attachmentCache{dir: cfg.AttachmentDir, logger: logger},

		attachmentFetches: make(chan struct{}, attachmentFetches),
		draftUploadDelay:  draftUploadDelay,
		draftTimers:       map[domain.AccountID]*time.Timer{},
		running:           map[domain.AccountID]*accountSync{},
		statuses:          map[domain.AccountID]*accountStatus{},
		passwordReads:     map[domain.AccountID]*passwordRead{},
		subscriptions:     map[*Subscription]struct{}{},
	}
}

// accountsRetryDelay is how long Run waits to read the accounts again after it failed.
const accountsRetryDelay = 30 * time.Second

// Run syncs every account until Stop is called or ctx ends, then waits for each
// account's loops to end.
func (s *Service) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		cancel()
		s.mu.Lock()
		s.stopSearch()
		s.mu.Unlock()
		wg.Wait()
		s.searches.Wait()
	}()

	size, err := s.messageStore.GetMessageBodiesSize(ctx)
	if err != nil {
		return fmt.Errorf("get message bodies size: %w", err)
	}

	s.bodyBytes.Store(size)
	s.attachments.deleteMissingMessages(ctx, s.messageStore)

	interrupted, err := s.outboxStore.FailInterruptedSends(ctx)
	if err != nil {
		return fmt.Errorf("fail interrupted sends: %w", err)
	}

	if interrupted {
		s.logger.WarnContext(ctx, "messages were being sent when the core stopped, so they wait in the outbox as failed")
		s.publishOutbox()
	}

	s.AccountsChanged()

	for {
		select {
		case <-s.stopped:
			return nil
		case <-ctx.Done():
			return nil
		case <-s.changed:
			if err := s.startAndStopAccounts(ctx, &wg); err != nil {
				s.logger.ErrorContext(ctx, "read accounts to sync failed", slog.Any("error", err))
				time.AfterFunc(accountsRetryDelay, s.AccountsChanged)
			}
		}
	}
}

// Stop ends Run. It is safe to call more than once, and before Run.
func (s *Service) Stop() {
	s.stopOnce.Do(func() { close(s.stopped) })
}

// serverSearchTimeout limits a server search, so a server that stops answering does not
// hold a connection open.
const serverSearchTimeout = 5 * time.Minute

// SearchServerParams is a search to run on every account's server.
type SearchServerParams struct {
	// Query is what the person typed; Gmail gets it as it is.
	Query string
	// Filter is the parsed query, for other servers, and to pick the mailboxes.
	Filter domain.SearchFilter
}

// SearchServer searches every account's server in the background, then fetches the
// bodies of its newest matches that have none, past the body limit, so local search
// finds them, and publishes their threads. A new search stops the one that runs. It
// never blocks, and does nothing once the service stopped.
func (s *Service) SearchServer(params SearchServerParams) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.searchCtx.Err() != nil {
		return
	}

	if s.cancelSearch != nil {
		s.cancelSearch()
	}

	ctx, cancel := context.WithTimeout(s.searchCtx, serverSearchTimeout)
	s.cancelSearch = cancel
	s.searches.Add(1)
	go func() {
		defer s.searches.Done()
		defer cancel()

		s.searchServers(ctx, params)
	}()
}

func (s *Service) searchServers(ctx context.Context, params SearchServerParams) {
	accounts, err := s.accountStore.ListAccounts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.logger.ErrorContext(ctx, "list accounts to search failed", slog.Any("error", err))
		}

		return
	}

	var wg sync.WaitGroup
	for _, account := range accounts {
		wg.Go(func() {
			a := newAccountSync(s, account, func() {})
			if err := a.searchServer(ctx, params); err != nil && ctx.Err() == nil {
				a.logger.WarnContext(ctx, "server search failed", slog.Any("error", err))
			}
		})
	}

	wg.Wait()
}

// AccountsChanged tells the service that accounts were added or removed, so it starts
// and stops their loops. It never blocks.
func (s *Service) AccountsChanged() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

func (s *Service) startAndStopAccounts(ctx context.Context, wg *sync.WaitGroup) error {
	accounts, err := s.accountStore.ListAccounts(ctx)
	if err != nil {
		return fmt.Errorf("list accounts: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	listed := map[domain.AccountID]bool{}
	for _, account := range accounts {
		listed[account.ID] = true
		if _, ok := s.running[account.ID]; ok {
			continue
		}

		accountCtx, cancel := context.WithCancel(ctx)
		a := newAccountSync(s, account, cancel)
		s.running[account.ID] = a
		s.statuses[account.ID] = &accountStatus{}
		s.publishProgressLocked(account.ID)
		s.publishStatusLocked(account.ID)

		wg.Add(3)
		go func() {
			defer wg.Done()
			a.runHeaders(accountCtx)
		}()
		go func() {
			defer wg.Done()
			a.runBodies(accountCtx)
		}()
		go func() {
			defer wg.Done()
			a.runOutbox(accountCtx)
		}()

		s.logger.InfoContext(ctx, "account sync started", slog.Int64("account_id", int64(account.ID)))
	}

	for id, a := range s.running {
		if listed[id] {
			continue
		}

		a.cancel()
		delete(s.running, id)
		delete(s.statuses, id)
		delete(s.passwordReads, id)
		s.logger.InfoContext(ctx, "account sync stopped", slog.Int64("account_id", int64(id)))
	}

	s.attachments.deleteAccountsExcept(listed)

	return nil
}

// FetchThreadBodies fetches the bodies of a thread's messages that have none, over a
// connection of its own, past the body limit. It returns domain.ErrThreadNotFound when
// the thread is gone.
func (s *Service) FetchThreadBodies(ctx context.Context, threadID domain.ThreadID) error {
	thread, err := s.messageStore.GetThreadByID(ctx, threadID)
	if err != nil {
		return fmt.Errorf("get thread: %w", err)
	}

	locations, err := s.messageStore.ListThreadMessagesWithoutBody(ctx, threadID)
	if err != nil {
		return fmt.Errorf("list thread messages without body: %w", err)
	}

	if len(locations) == 0 {
		return nil
	}

	account, err := s.accountStore.GetAccountByID(ctx, thread.AccountID)
	if err != nil {
		return fmt.Errorf("get account: %w", err)
	}

	a := newAccountSync(s, account, func() {})
	client, err := a.connect(ctx)
	if err != nil {
		return err
	}
	defer a.disconnect(ctx, client)

	if _, err := a.fetchBodies(ctx, client, locations); err != nil {
		return fmt.Errorf("fetch bodies: %w", err)
	}

	return nil
}

// Phase is what an account's sync is doing.
type Phase int

// The phases of an account's sync.
const (
	PhaseConnecting Phase = iota + 1
	PhaseHeaders
	PhaseBodies
	PhaseIdle
	PhasePaused
)

// Progress is how far an account's sync has come. Done and Total count messages in
// PhaseHeaders and PhaseBodies. Err says why the last attempt failed in
// PhaseConnecting, or why the sync is paused.
type Progress struct {
	AccountID domain.AccountID
	Phase     Phase
	Done      int64
	Total     int64
	Err       string
}

// accountStatus is what the account's two loops last reported.
type accountStatus struct {
	connected  bool
	connectErr string
	// problem says in plain words why the last attempt failed, and authFailed whether the
	// server refused the password.
	problem       string
	authFailed    bool
	paused        string
	headersSynced bool
	headersDone   int64
	headersTotal  int64
	bodiesSynced  bool
	bodiesDone    int64
	bodiesTotal   int64
}

func (st *accountStatus) progress(id domain.AccountID) Progress {
	switch {
	case st.paused != "":
		return Progress{AccountID: id, Phase: PhasePaused, Err: st.paused}
	case !st.connected:
		return Progress{AccountID: id, Phase: PhaseConnecting, Err: st.connectErr}
	case !st.headersSynced:
		return Progress{AccountID: id, Phase: PhaseHeaders, Done: st.headersDone, Total: st.headersTotal}
	case !st.bodiesSynced:
		return Progress{AccountID: id, Phase: PhaseBodies, Done: st.bodiesDone, Total: st.bodiesTotal}
	default:
		return Progress{AccountID: id, Phase: PhaseIdle}
	}
}

// status is how the account's sync goes. An account is OK once its headers are synced;
// bodies keep coming in the background.
func (st *accountStatus) status(id domain.AccountID) domain.AccountStatus {
	switch {
	case st.paused != "":
		return domain.AccountStatus{AccountID: id, State: domain.SyncStatePaused, Message: st.paused}
	case st.connected && st.headersSynced:
		return domain.AccountStatus{AccountID: id, State: domain.SyncStateOK}
	case st.connected:
		return domain.AccountStatus{AccountID: id, State: domain.SyncStateSyncing}
	case st.authFailed:
		return domain.AccountStatus{AccountID: id, State: domain.SyncStateAuthFailed, Message: st.problem}
	case st.problem != "":
		return domain.AccountStatus{AccountID: id, State: domain.SyncStateConnectionError, Message: st.problem}
	default:
		return domain.AccountStatus{AccountID: id, State: domain.SyncStateSyncing}
	}
}

// updateStatus changes an account's status and tells the subscribers when its progress
// or status changed.
func (s *Service) updateStatus(id domain.AccountID, update func(*accountStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.updateStatusLocked(id, update)
}

func (s *Service) updateStatusLocked(id domain.AccountID, update func(*accountStatus)) {
	st, ok := s.statuses[id]
	if !ok {
		return
	}

	progress := st.progress(id)
	status := st.status(id)
	update(st)
	if st.progress(id) != progress {
		s.publishProgressLocked(id)
	}

	if st.status(id) != status {
		s.publishStatusLocked(id)
	}
}

func (s *Service) publishProgressLocked(id domain.AccountID) {
	progress := s.statuses[id].progress(id)
	for sub := range s.subscriptions {
		sub.addProgress(progress)
	}
}

func (s *Service) publishStatusLocked(id domain.AccountID) {
	status := s.statuses[id].status(id)
	for sub := range s.subscriptions {
		sub.addStatus(status)
	}
}

// AccountStatus is how the sync of the account with id goes. An account whose sync has
// not started yet is syncing.
func (s *Service) AccountStatus(id domain.AccountID) domain.AccountStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	st, ok := s.statuses[id]
	if !ok {
		return domain.AccountStatus{AccountID: id, State: domain.SyncStateSyncing}
	}

	return st.status(id)
}

// RestartAccount connects the sync of the account with id again now, with the password
// the keychain holds, instead of after the wait that follows a failure, and lets it read
// the keychain again after a refusal. A sync that is
// connected keeps its connection. It never blocks.
func (s *Service) RestartAccount(id domain.AccountID) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if read, ok := s.passwordReads[id]; ok {
		read.refused.Store(false)
	}

	a, ok := s.running[id]
	if !ok {
		return
	}

	// A connected header loop keeps its connection, but the body and outbox loops may
	// wait on a refused keychain.
	a.restart()
	if st, ok := s.statuses[id]; ok && st.connected {
		return
	}

	s.updateStatusLocked(id, func(st *accountStatus) {
		st.connectErr = ""
		st.problem = ""
		st.authFailed = false
		st.paused = ""
	})
}

// passwordRead serializes an account's keychain reads, so its loops never show two
// prompts at once, and remembers a refusal, so none asks again before a restart.
type passwordRead struct {
	mu      sync.Mutex
	refused atomic.Bool
}

func (s *Service) passwordRead(id domain.AccountID) *passwordRead {
	s.mu.Lock()
	defer s.mu.Unlock()

	read, ok := s.passwordReads[id]
	if !ok {
		read = &passwordRead{}
		s.passwordReads[id] = read
	}

	return read
}

// ChangesQueued tells the loop of each account that local writes wait for its server,
// so it sends them now instead of after its IDLE. It never blocks.
func (s *Service) ChangesQueued(accountIDs []domain.AccountID) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, id := range accountIDs {
		if a, ok := s.running[id]; ok {
			a.wake()
		}
	}
}

// OutboxChanged tells the subscribers that the outbox changed, and the loop of the
// account with accountID that a message may be due. It never blocks.
func (s *Service) OutboxChanged(accountID domain.AccountID) {
	s.mu.Lock()
	if a, ok := s.running[accountID]; ok {
		select {
		case a.outboxWanted <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()

	s.publishOutbox()
}

// PublishOutbox tells the subscribers that the outbox changed.
func (s *Service) PublishOutbox() {
	s.publishOutbox()
}

func (s *Service) publishOutbox() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for sub := range s.subscriptions {
		sub.addOutbox()
	}
}

// PublishThreads tells the subscribers that the threads with ids changed.
func (s *Service) PublishThreads(ids []domain.ThreadID) {
	s.publishThreads(ids)
}

func (s *Service) publishThreads(ids []domain.ThreadID) {
	if len(ids) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for sub := range s.subscriptions {
		sub.addThreads(ids)
	}
}

func (s *Service) publishArrivals(arrivals []domain.Arrival) {
	if len(arrivals) == 0 {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for sub := range s.subscriptions {
		sub.addArrivals(arrivals)
	}
}

// Subscription collects sync events for one reader. A reader that falls behind gets the
// latest progress and status of each account and each changed thread once.
type Subscription struct {
	ready chan struct{}

	mu       sync.Mutex
	progress map[domain.AccountID]Progress
	statuses map[domain.AccountID]domain.AccountStatus
	threads  map[domain.ThreadID]struct{}
	arrivals []domain.Arrival
	outbox   bool
}

// Events are what a Subscription collected since the last Take.
type Events struct {
	// Progress holds the latest progress of each account that changed, by account ID.
	Progress []Progress
	// Statuses holds the latest status of each account whose status changed, by account
	// ID.
	Statuses []domain.AccountStatus
	// Threads are the IDs of the threads that changed, in order.
	Threads []domain.ThreadID
	// Arrivals are the messages that came into an inbox, in the order they came.
	Arrivals []domain.Arrival
	// Outbox is set when the outbox changed.
	Outbox bool
}

// Subscribe starts collecting sync events, beginning with the progress and status of
// every account and the outbox, until ctx ends.
func (s *Service) Subscribe(ctx context.Context) *Subscription {
	sub := &Subscription{
		ready:    make(chan struct{}, 1),
		progress: map[domain.AccountID]Progress{},
		statuses: map[domain.AccountID]domain.AccountStatus{},
		threads:  map[domain.ThreadID]struct{}{},
		outbox:   true,
	}
	sub.notify()

	s.mu.Lock()
	s.subscriptions[sub] = struct{}{}
	for id, st := range s.statuses {
		sub.addProgress(st.progress(id))
		sub.addStatus(st.status(id))
	}
	s.mu.Unlock()

	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		delete(s.subscriptions, sub)
		s.mu.Unlock()
	})

	return sub
}

// Ready receives a value when events wait to be taken.
func (sub *Subscription) Ready() <-chan struct{} {
	return sub.ready
}

// Take returns the events collected since the last Take.
func (sub *Subscription) Take() Events {
	sub.mu.Lock()
	defer sub.mu.Unlock()

	var events Events
	for _, p := range sub.progress {
		events.Progress = append(events.Progress, p)
	}

	slices.SortFunc(events.Progress, func(a, b Progress) int { return cmp.Compare(a.AccountID, b.AccountID) })

	for _, st := range sub.statuses {
		events.Statuses = append(events.Statuses, st)
	}

	slices.SortFunc(events.Statuses, func(a, b domain.AccountStatus) int { return cmp.Compare(a.AccountID, b.AccountID) })

	for id := range sub.threads {
		events.Threads = append(events.Threads, id)
	}

	slices.Sort(events.Threads)
	events.Arrivals = sub.arrivals
	sub.arrivals = nil
	events.Outbox = sub.outbox
	clear(sub.progress)
	clear(sub.statuses)
	clear(sub.threads)
	sub.outbox = false

	return events
}

func (sub *Subscription) addProgress(p Progress) {
	sub.mu.Lock()
	sub.progress[p.AccountID] = p
	sub.mu.Unlock()
	sub.notify()
}

func (sub *Subscription) addStatus(st domain.AccountStatus) {
	sub.mu.Lock()
	sub.statuses[st.AccountID] = st
	sub.mu.Unlock()
	sub.notify()
}

func (sub *Subscription) addThreads(ids []domain.ThreadID) {
	sub.mu.Lock()
	for _, id := range ids {
		sub.threads[id] = struct{}{}
	}
	sub.mu.Unlock()
	sub.notify()
}

func (sub *Subscription) addArrivals(arrivals []domain.Arrival) {
	sub.mu.Lock()
	sub.arrivals = append(sub.arrivals, arrivals...)
	sub.mu.Unlock()
	sub.notify()
}

func (sub *Subscription) addOutbox() {
	sub.mu.Lock()
	sub.outbox = true
	sub.mu.Unlock()
	sub.notify()
}

func (sub *Subscription) notify() {
	select {
	case sub.ready <- struct{}{}:
	default:
	}
}
