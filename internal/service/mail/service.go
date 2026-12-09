package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
)

// The errors the service returns to clients.
var (
	ErrThreadNotFound   = apperr.NotFound("thread not found")
	ErrInvalidPageSize  = apperr.Invalid("page size must not be negative")
	ErrInvalidPageToken = apperr.Invalid("page token is not valid")
	ErrNoTrashMailbox   = apperr.FailedPrecondition("the account has no Trash mailbox to delete to")
	ErrSpaceNotFound    = apperr.NotFound("space not found")
	ErrInvalidLimit     = apperr.Invalid("limit must not be negative")
	ErrMailboxNotFound  = apperr.NotFound("mailbox not found")
	ErrOtherAccount     = apperr.Invalid("the mailbox belongs to another account than the thread")
	ErrNoJunkMailbox    = apperr.FailedPrecondition("the account has no Junk mailbox")
	ErrNoInboxMailbox   = apperr.FailedPrecondition("the account has no Inbox")
)

// The page sizes of ListThreads. A larger page size is cut to maxPageSize.
const (
	defaultPageSize = 50
	maxPageSize     = 200
)

// The scan of ListThreads: a thread with many matches takes several rows, so each batch
// reads twice as many rows as the one before, up to maxBatchSize, and a page stops after
// maxBatches with a token to carry on.
const (
	maxBatches   = 6
	maxBatchSize = 1000
)

// bodyFetchTimeout limits how long GetThread waits for missing bodies before it returns
// the thread without them.
const bodyFetchTimeout = 30 * time.Second

// SearchStore finds messages through the full-text index.
type SearchStore interface {
	SearchMessages(ctx context.Context, filter domain.SearchFilter) ([]domain.MessageMatch, error)
	ListRecentSubjects(ctx context.Context, word string, limit int) ([]string, error)
	CountUnreadThreads(ctx context.Context, filter domain.SearchFilter) (int, error)
}

// MessageStore reads the threads, their messages, and the addresses mail was sent with
// and received at, and changes them locally until the sync sends the changes to the servers.
type MessageStore interface {
	ListThreadSummaries(ctx context.Context, ids []domain.MessageID, trash domain.TrashScope) ([]domain.ThreadSummary, error)
	ListThreadMessages(ctx context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error)
	ListContactsByPrefix(ctx context.Context, prefix string, limit int) ([]domain.Contact, error)
	SetThreadsSeen(ctx context.Context, ids []domain.ThreadID, seen bool) (domain.LocalChange, error)
	SetThreadsFlagged(ctx context.Context, ids []domain.ThreadID, flagged bool) (domain.LocalChange, error)
	ArchiveThreads(ctx context.Context, ids []domain.ThreadID) (domain.LocalChange, error)
	DeleteThreads(ctx context.Context, ids []domain.ThreadID) (domain.LocalChange, error)
	MoveThreads(ctx context.Context, ids []domain.ThreadID, mailboxID domain.MailboxID) (domain.LocalChange, error)
	SetThreadsJunk(ctx context.Context, ids []domain.ThreadID, junk bool) (domain.LocalChange, error)
	UndoMove(ctx context.Context, move domain.Move) (domain.LocalChange, error)
	GetMessageByID(ctx context.Context, id domain.MessageID) (domain.Message, error)
	GetMessageBody(ctx context.Context, id domain.MessageID) (domain.MessageBody, error)
	ListReceivedAddresses(ctx context.Context, limit int) ([]domain.ReceivedAddress, error)
	GetLatestReceivingAccountID(ctx context.Context, email string) (domain.AccountID, error)
	GetAttachment(ctx context.Context, messageID domain.MessageID, part string) (domain.Attachment, error)
	GetAttachmentByContentID(ctx context.Context, messageID domain.MessageID, contentID string) (domain.Attachment, error)
	SaveDraft(ctx context.Context, version domain.DraftVersion) (domain.SavedDraft, error)
	GetDraft(ctx context.Context, id domain.MessageID) (domain.Draft, error)
	DeleteDraft(ctx context.Context, id domain.MessageID) (domain.LocalChange, error)
}

// MailboxStore reads the mailboxes of the accounts.
type MailboxStore interface {
	GetMailboxByID(ctx context.Context, id domain.MailboxID) (domain.Mailbox, error)
	ListMailboxesByAccount(ctx context.Context, accountID domain.AccountID) ([]domain.Mailbox, error)
	ListMailboxSummaries(ctx context.Context) ([]domain.MailboxSummary, error)
}

// AccountStore lists the accounts mail is sent from.
type AccountStore interface {
	ListAccounts(ctx context.Context) ([]domain.Account, error)
}

// OutboxStore keeps the messages waiting to leave.
type OutboxStore interface {
	CreateOutboxMessage(ctx context.Context, message domain.OutboxMessage) (domain.OutboxID, error)
	ListOutboxMessages(ctx context.Context) ([]domain.OutboxMessage, error)
	DeleteWaitingOutboxMessage(ctx context.Context, id domain.OutboxID) error
}

// RemoteContentStore keeps the senders whose mail loads remote content, and the
// messages whose remote content the person loaded.
type RemoteContentStore interface {
	AllowRemoteContent(ctx context.Context, id domain.MessageID, at time.Time) error
	TrustSender(ctx context.Context, sender domain.TrustedSender) error
	ListTrustedSenders(ctx context.Context) ([]domain.TrustedSender, error)
	DeleteTrustedSender(ctx context.Context, sender string) error
}

// ConfigService gives the settings of config.toml, such as the send delay and the
// Spaces.
type ConfigService interface {
	Current() (config.Config, []config.Problem)
}

// SyncService fetches bodies, searches the servers, tells the app which threads
// changed, sends local writes to the servers, and keeps the attachments.
type SyncService interface {
	FetchThreadBodies(ctx context.Context, threadID domain.ThreadID) error
	SearchServer(params inbiesync.SearchServerParams)
	PublishThreads(ids []domain.ThreadID)
	ChangesQueued(accountIDs []domain.AccountID)
	OutboxChanged(accountID domain.AccountID)
	PublishOutbox()
	OpenAttachment(ctx context.Context, attachment domain.Attachment) (*os.File, error)
	DraftSaved(accountID domain.AccountID)
	PutAttachments(params inbiesync.PutAttachmentsParams) error
	DeleteAttachments(accountID domain.AccountID, ids []domain.MessageID)
}

// Service lists, opens, searches, changes and sends the mail.
type Service struct {
	logger             *slog.Logger
	searchStore        SearchStore
	messageStore       MessageStore
	mailboxStore       MailboxStore
	accountStore       AccountStore
	outboxStore        OutboxStore
	remoteContentStore RemoteContentStore
	configService      ConfigService
	syncService        SyncService
	// location is the time zone of the days in after: and before:, and of the dates a
	// reply quotes.
	location *time.Location
	now      func() time.Time
	// draftMu keeps a draft's save and the caching of its files apart from its delete,
	// so a delete never runs between the two and leaves the files behind.
	draftMu sync.Mutex
}

// New creates the mail service.
func New(
	logger *slog.Logger,
	searchStore SearchStore,
	messageStore MessageStore,
	mailboxStore MailboxStore,
	accountStore AccountStore,
	outboxStore OutboxStore,
	remoteContentStore RemoteContentStore,
	configService ConfigService,
	syncService SyncService,
) *Service {
	return &Service{
		logger:             logger,
		searchStore:        searchStore,
		messageStore:       messageStore,
		mailboxStore:       mailboxStore,
		accountStore:       accountStore,
		outboxStore:        outboxStore,
		remoteContentStore: remoteContentStore,
		configService:      configService,
		syncService:        syncService,
		location:           time.Local,
		now:                time.Now,
	}
}

// View is a list of the sidebar: mail with a mailbox role across accounts, such as All
// Inboxes with the inbox role, the mail of one mailbox, flagged mail, or a Space's inbox
// mail. Mail in the trash or the junk mailbox is left out, except in their own lists.
type View struct {
	Role      *domain.MailboxRole
	MailboxID *domain.MailboxID
	Flagged   bool
	// SpaceID keeps the mail of that Space, in the inbox unless Role says otherwise.
	SpaceID string
}

// ListThreadsParams selects a page of threads. Query is what the person typed in the
// search bar; an in: operator in it replaces the view's role or mailbox. Unread keeps threads with
// unread mail that matches. SearchServer asks every account's server too, when the
// person pressed Return: matches found there show up later through ThreadsChanged.
type ListThreadsParams struct {
	View         View
	Query        string
	Unread       bool
	SearchServer bool
	PageSize     int
	PageToken    string
}

// ListThreadsResult is a page of threads, newest first, and the token of the next page,
// empty after the last.
type ListThreadsResult struct {
	Threads       []domain.ThreadSummary
	NextPageToken string
}

// ListThreads returns the threads with mail that the view and query select, each once,
// at its newest matching message, newest first.
func (s *Service) ListThreads(ctx context.Context, params ListThreadsParams) (ListThreadsResult, error) {
	pageSize, err := pageSizeOf(params.PageSize)
	if err != nil {
		return ListThreadsResult{}, err
	}

	cursor, err := cursorFromPageToken(params.PageToken)
	if err != nil {
		return ListThreadsResult{}, err
	}

	filter := ParseQuery(params.Query, s.location)
	view := params.View
	if view.SpaceID != "" {
		cfg, _ := s.configService.Current()
		spaceFilter, ok := cfg.SpaceFilter(view.SpaceID)
		if !ok {
			return ListThreadsResult{}, ErrSpaceNotFound
		}

		filter.DeliveredTo = &spaceFilter
		if view.Role == nil {
			view.Role = new(domain.MailboxRoleInbox)
		}
	}

	if filter.Role == nil && !filter.Anywhere {
		if err := s.applyView(ctx, &filter, view); err != nil {
			return ListThreadsResult{}, err
		}
	}

	if params.View.Flagged {
		filter.Flagged = true
	}

	if params.Unread {
		filter.Seen = new(false)
	}

	if params.SearchServer && cursor == nil && hasText(filter) {
		s.syncService.SearchServer(inbiesync.SearchServerParams{Query: params.Query, Filter: filter})
	}

	matches, next, err := s.listThreadMatches(ctx, filter, cursor, pageSize)
	if err != nil {
		return ListThreadsResult{}, err
	}

	ids := make([]domain.MessageID, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}

	threads, err := s.messageStore.ListThreadSummaries(ctx, ids, filter.TrashScope())
	if err != nil {
		return ListThreadsResult{}, fmt.Errorf("list thread summaries: %w", err)
	}

	result := ListThreadsResult{Threads: threads}
	if next != nil {
		result.NextPageToken = strconv.FormatInt(int64(*next), 10)
	}

	return result, nil
}

// applyView narrows filter to the view's role or mailbox. A mailbox that is a trash or a
// junk mailbox lists the mail there, which other lists leave out.
func (s *Service) applyView(ctx context.Context, filter *domain.SearchFilter, view View) error {
	if view.Role != nil {
		filter.Role = new(*view.Role)
	}

	if view.MailboxID == nil {
		return nil
	}

	mailbox, err := s.mailboxStore.GetMailboxByID(ctx, *view.MailboxID)
	if err != nil {
		if errors.Is(err, domain.ErrMailboxNotFound) {
			return ErrMailboxNotFound
		}

		return fmt.Errorf("get mailbox: %w", err)
	}

	filter.MailboxID = &mailbox.ID
	if mailbox.Role != nil && (*mailbox.Role == domain.MailboxRoleTrash || *mailbox.Role == domain.MailboxRoleJunk) {
		filter.Role = mailbox.Role
	}

	return nil
}

// listThreadMatches returns up to pageSize threads' newest matches of filter older than
// cursor, newest first, and the cursor of the next page, nil after the last. It reads
// matching messages in batches by ID, keeps the first of each thread, and drops a thread
// with a match at or after cursor, which an earlier page showed. The batches start at
// twice the page, since replies put a thread in the window more than once, and the
// threads are checked against earlier pages once per round, because each check reads
// the words' matches again.
func (s *Service) listThreadMatches(ctx context.Context, filter domain.SearchFilter, cursor *domain.MessageID, pageSize int) ([]domain.MessageMatch, *domain.MessageID, error) {
	var picked []domain.MessageMatch
	seen := map[domain.ThreadID]bool{}
	scan, size := cursor, min(2*pageSize, maxBatchSize)
	exhausted := false
	for batch := 0; batch < maxBatches && len(picked) <= pageSize && !exhausted; {
		var fresh []domain.MessageMatch
		for ; batch < maxBatches && len(picked)+len(fresh) <= pageSize && !exhausted; batch++ {
			batchFilter := filter
			batchFilter.Cursor, batchFilter.Limit = scan, size
			matches, err := s.searchStore.SearchMessages(ctx, batchFilter)
			if err != nil {
				return nil, nil, fmt.Errorf("search messages: %w", err)
			}

			for _, m := range matches {
				if !seen[m.ThreadID] {
					seen[m.ThreadID] = true
					fresh = append(fresh, m)
				}
			}

			exhausted = len(matches) < size
			if len(matches) > 0 {
				scan = &matches[len(matches)-1].ID
			}

			size = min(size*2, maxBatchSize)
		}

		if cursor != nil && len(fresh) > 0 {
			var err error
			fresh, err = s.dropShownThreads(ctx, filter, *cursor, fresh)
			if err != nil {
				return nil, nil, err
			}
		}

		picked = append(picked, fresh...)
	}

	switch {
	case len(picked) > pageSize:
		picked = picked[:pageSize]

		return picked, &picked[pageSize-1].ID, nil
	case exhausted:
		return picked, nil, nil
	default:
		return picked, scan, nil
	}
}

// dropShownThreads drops the matches whose thread has a match at or after since.
func (s *Service) dropShownThreads(ctx context.Context, filter domain.SearchFilter, since domain.MessageID, matches []domain.MessageMatch) ([]domain.MessageMatch, error) {
	probe := filter
	probe.Cursor, probe.Since, probe.Limit = nil, &since, len(matches)
	probe.ThreadIDs = make([]domain.ThreadID, len(matches))
	for i, m := range matches {
		probe.ThreadIDs[i] = m.ThreadID
	}

	shown, err := s.searchStore.SearchMessages(ctx, probe)
	if err != nil {
		return nil, fmt.Errorf("search shown threads: %w", err)
	}

	if len(shown) == 0 {
		return matches, nil
	}

	return slices.DeleteFunc(matches, func(m domain.MessageMatch) bool {
		return slices.ContainsFunc(shown, func(sh domain.MessageMatch) bool { return sh.ThreadID == m.ThreadID })
	}), nil
}

// hasText reports whether filter looks for text, which a server can search for.
func hasText(filter domain.SearchFilter) bool {
	return len(filter.Words) > 0 || len(filter.Phrases) > 0 || len(filter.ColumnWords) > 0 || len(filter.From) > 0 || len(filter.To) > 0
}

func pageSizeOf(size int) (int, error) {
	switch {
	case size < 0:
		return 0, ErrInvalidPageSize
	case size == 0:
		return defaultPageSize, nil
	default:
		return min(size, maxPageSize), nil
	}
}

func cursorFromPageToken(token string) (*domain.MessageID, error) {
	if token == "" {
		return nil, nil
	}

	n, err := strconv.ParseInt(token, 10, 64)
	if err != nil {
		return nil, ErrInvalidPageToken
	}

	return new(domain.MessageID(n)), nil
}

// GetThread returns the messages of the thread with id, oldest first, with their
// bodies. Bodies not stored yet are fetched first; when that fails, the messages
// come without them.
func (s *Service) GetThread(ctx context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error) {
	messages, err := s.listThreadMessages(ctx, id)
	if err != nil {
		return nil, err
	}

	if !slices.ContainsFunc(messages, func(m domain.ThreadMessage) bool { return m.Body == nil }) {
		return messages, nil
	}

	fetchCtx, cancel := context.WithTimeout(ctx, bodyFetchTimeout)
	defer cancel()

	if err := s.syncService.FetchThreadBodies(fetchCtx, id); err != nil {
		if errors.Is(err, domain.ErrThreadNotFound) {
			return nil, ErrThreadNotFound
		}

		if ctx.Err() != nil {
			return nil, fmt.Errorf("fetch thread bodies: %w", err)
		}

		s.logger.WarnContext(ctx, "thread bodies not fetched",
			slog.Int64("thread_id", int64(id)),
			slog.Any("error", err),
		)

		return messages, nil
	}

	return s.listThreadMessages(ctx, id)
}

func (s *Service) listThreadMessages(ctx context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error) {
	messages, err := s.messageStore.ListThreadMessages(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrThreadNotFound) {
			return nil, ErrThreadNotFound
		}

		return nil, fmt.Errorf("list thread messages: %w", err)
	}

	if len(messages) == 0 {
		return nil, ErrThreadNotFound
	}

	return messages, nil
}
