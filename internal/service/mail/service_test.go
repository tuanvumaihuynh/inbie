package mail_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
)

// fakeSearchStore matches every message it holds, whatever the words, and pages and
// groups them as the store does.
type fakeSearchStore struct {
	mail.SearchStore

	matches  []domain.MessageMatch
	err      error
	filters  []domain.SearchFilter
	subjects []string
	words    []string
}

func (f *fakeSearchStore) SearchMessages(_ context.Context, filter domain.SearchFilter) ([]domain.MessageMatch, error) {
	f.filters = append(f.filters, filter)
	if f.err != nil {
		return nil, f.err
	}

	all := slices.Clone(f.matches)
	slices.SortFunc(all, func(a, b domain.MessageMatch) int { return cmp.Compare(b.ID, a.ID) })

	var got []domain.MessageMatch
	newest := map[domain.ThreadID]bool{}
	for _, m := range all {
		if filter.Cursor != nil && m.ID >= *filter.Cursor || filter.Since != nil && m.ID < *filter.Since {
			continue
		}

		if filter.ThreadIDs != nil {
			if !slices.Contains(filter.ThreadIDs, m.ThreadID) || newest[m.ThreadID] {
				continue
			}

			newest[m.ThreadID] = true
		}

		if len(got) < filter.Limit {
			got = append(got, m)
		}
	}

	return got, nil
}

func (f *fakeSearchStore) ListRecentSubjects(_ context.Context, word string, limit int) ([]string, error) {
	f.words = append(f.words, word)
	if f.err != nil {
		return nil, f.err
	}

	return f.subjects[:min(limit, len(f.subjects))], nil
}

type fakeMessageStore struct {
	mail.MessageStore

	mu       sync.Mutex
	threads  [][]domain.ThreadMessage
	err      error
	scopes   []domain.TrashScope
	contacts []domain.Contact
	prefixes []string
}

func (f *fakeMessageStore) ListThreadSummaries(_ context.Context, ids []domain.MessageID, trash domain.TrashScope) ([]domain.ThreadSummary, error) {
	f.scopes = append(f.scopes, trash)
	if f.err != nil {
		return nil, f.err
	}

	summaries := make([]domain.ThreadSummary, len(ids))
	for i, id := range ids {
		summaries[i] = domain.ThreadSummary{MessageID: id}
	}

	return summaries, nil
}

// ListThreadMessages returns the next of threads, the last one again once they run out.
func (f *fakeMessageStore) ListThreadMessages(_ context.Context, _ domain.ThreadID) ([]domain.ThreadMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return nil, f.err
	}

	next := f.threads[0]
	if len(f.threads) > 1 {
		f.threads = f.threads[1:]
	}

	return next, nil
}

func (f *fakeMessageStore) ListContactsByPrefix(_ context.Context, prefix string, limit int) ([]domain.Contact, error) {
	f.prefixes = append(f.prefixes, prefix)
	if f.err != nil {
		return nil, f.err
	}

	return f.contacts[:min(limit, len(f.contacts))], nil
}

type fakeSyncService struct {
	mu        sync.Mutex
	published []domain.ThreadID
	queued    []domain.AccountID

	fetchErr error
	fetched  []domain.ThreadID
	searches []inbiesync.SearchServerParams
	deadline bool

	outbox          []domain.AccountID
	outboxPublished int

	attachmentDir string
	opened        []domain.Attachment
	openErr       error

	draftsSaved []domain.AccountID
	putFiles    []inbiesync.PutAttachmentsParams
	discarded   []domain.MessageID
	// beforePut runs before PutAttachments writes, when it is set.
	beforePut func(params inbiesync.PutAttachmentsParams)
	// cacheEvents are the writes and deletes of cached attachments, in order.
	cacheEvents []string
}

func (f *fakeSyncService) DraftSaved(accountID domain.AccountID) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.draftsSaved = append(f.draftsSaved, accountID)
}

// PutAttachments records the files and writes them in attachmentDir, where
// OpenAttachment finds them.
func (f *fakeSyncService) PutAttachments(params inbiesync.PutAttachmentsParams) error {
	if f.beforePut != nil {
		f.beforePut(params)
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.cacheEvents = append(f.cacheEvents, fmt.Sprintf("put %d", params.MessageID))
	f.putFiles = append(f.putFiles, params)
	for part, data := range params.Files {
		if err := os.WriteFile(filepath.Join(f.attachmentDir, part), data, 0o600); err != nil {
			return err
		}
	}

	return nil
}

func (f *fakeSyncService) DeleteAttachments(_ domain.AccountID, ids []domain.MessageID) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.discarded = append(f.discarded, ids...)
	for _, id := range ids {
		f.cacheEvents = append(f.cacheEvents, fmt.Sprintf("delete %d", id))
	}
}

// OpenAttachment opens the file named for the attachment's part in attachmentDir.
func (f *fakeSyncService) OpenAttachment(_ context.Context, attachment domain.Attachment) (*os.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.opened = append(f.opened, attachment)
	if f.openErr != nil {
		return nil, f.openErr
	}

	return os.Open(filepath.Join(f.attachmentDir, attachment.Part))
}

func (f *fakeSyncService) FetchThreadBodies(ctx context.Context, id domain.ThreadID) error {
	f.fetched = append(f.fetched, id)
	_, f.deadline = ctx.Deadline()

	return f.fetchErr
}

func (f *fakeSyncService) SearchServer(params inbiesync.SearchServerParams) {
	f.searches = append(f.searches, params)
}

func (f *fakeSyncService) PublishThreads(ids []domain.ThreadID) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.published = append(f.published, ids...)
}

func (f *fakeSyncService) ChangesQueued(ids []domain.AccountID) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.queued = append(f.queued, ids...)
}

func (f *fakeSyncService) OutboxChanged(id domain.AccountID) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.outbox = append(f.outbox, id)
}

func (f *fakeSyncService) PublishOutbox() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.outboxPublished++
}

func newService(search *fakeSearchStore, messages *fakeMessageStore, syncService *fakeSyncService) *mail.Service {
	return mail.New(slog.New(slog.NewTextHandler(io.Discard, nil)), search, messages, &fakeMailboxStore{}, nil, nil, nil, &fakeConfig{}, syncService)
}

func role(r domain.MailboxRole) *domain.MailboxRole {
	return &r
}

func TestListThreadsBuildsTheFilter(t *testing.T) {
	tests := []struct {
		name   string
		params mail.ListThreadsParams
		want   domain.SearchFilter
		scope  domain.TrashScope
	}{
		{
			name:   "all inboxes",
			params: mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleInbox)}},
			want:   domain.SearchFilter{Role: role(domain.MailboxRoleInbox)},
		},
		{
			name:   "flagged outside the trash",
			params: mail.ListThreadsParams{View: mail.View{Flagged: true}},
			want:   domain.SearchFilter{Flagged: true},
		},
		{
			name:   "trash",
			params: mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleTrash)}},
			want:   domain.SearchFilter{Role: role(domain.MailboxRoleTrash)},
			scope:  domain.TrashScopeOnly,
		},
		{
			name:   "a search keeps the view",
			params: mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleSent)}, Query: "invoice is:unread"},
			want:   domain.SearchFilter{Words: []string{"invoice"}, Seen: new(false), Role: role(domain.MailboxRoleSent)},
		},
		{
			name:   "in: replaces the view's role",
			params: mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleInbox)}, Query: "in:trash invoice"},
			want:   domain.SearchFilter{Words: []string{"invoice"}, Role: role(domain.MailboxRoleTrash)},
			scope:  domain.TrashScopeOnly,
		},
		{
			name:   "in:anywhere drops the view's role",
			params: mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleInbox)}, Query: "in:anywhere"},
			want:   domain.SearchFilter{Anywhere: true},
			scope:  domain.TrashScopeAll,
		},
		{
			name:   "flagged view with a search",
			params: mail.ListThreadsParams{View: mail.View{Flagged: true}, Query: "from:lena"},
			want:   domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnFrom, Word: "lena"}}, Flagged: true},
		},
		{
			name:   "the unread toggle",
			params: mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleInbox)}, Query: "is:read", Unread: true},
			want:   domain.SearchFilter{Seen: new(false), Role: role(domain.MailboxRoleInbox)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			search := &fakeSearchStore{}
			messages := &fakeMessageStore{}
			_, err := newService(search, messages, &fakeSyncService{}).ListThreads(t.Context(), tt.params)
			require.NoError(t, err)

			require.Len(t, search.filters, 1)
			want := tt.want
			want.Limit = 100
			assert.Equal(t, want, search.filters[0])
			assert.Equal(t, []domain.TrashScope{tt.scope}, messages.scopes)
		})
	}
}

func TestListThreadsDoesNotChangeTheView(t *testing.T) {
	inbox := domain.MailboxRoleInbox
	view := mail.View{Role: &inbox}
	_, err := newService(&fakeSearchStore{}, &fakeMessageStore{}, &fakeSyncService{}).ListThreads(t.Context(), mail.ListThreadsParams{View: view, Query: "in:sent"})
	require.NoError(t, err)
	assert.Equal(t, domain.MailboxRoleInbox, inbox)
}

// threadMatches makes n messages in threads, newest first: message i is in thread
// threadOf(i).
func threadMatches(n int, threadOf func(int) int) []domain.MessageMatch {
	matches := make([]domain.MessageMatch, n)
	for i := range matches {
		matches[i] = domain.MessageMatch{ID: domain.MessageID(1000 - i), ThreadID: domain.ThreadID(threadOf(i))}
	}

	return matches
}

// listAll pages through ListThreads and returns every row's message and the pages.
func listAll(t *testing.T, service *mail.Service, pageSize int) ([]domain.MessageID, int) {
	t.Helper()

	var ids []domain.MessageID
	params := mail.ListThreadsParams{PageSize: pageSize}
	for pages := 1; ; pages++ {
		res, err := service.ListThreads(t.Context(), params)
		require.NoError(t, err)
		require.LessOrEqual(t, len(res.Threads), pageSize)

		for _, thread := range res.Threads {
			ids = append(ids, thread.MessageID)
		}

		if res.NextPageToken == "" {
			return ids, pages
		}

		require.Less(t, pages, 100)
		params.PageToken = res.NextPageToken
	}
}

func TestListThreadsShowsEachThreadOnce(t *testing.T) {
	tests := []struct {
		name     string
		matches  []domain.MessageMatch
		pageSize int
		want     []domain.MessageID
	}{
		{
			name:     "one message per thread",
			matches:  threadMatches(7, func(i int) int { return i }),
			pageSize: 3,
			want:     []domain.MessageID{1000, 999, 998, 997, 996, 995, 994},
		},
		{
			name:     "a thread at its newest message",
			matches:  threadMatches(6, func(i int) int { return i % 2 }),
			pageSize: 1,
			want:     []domain.MessageID{1000, 999},
		},
		{
			name:     "a thread across pages",
			matches:  threadMatches(10, func(i int) int { return []int{1, 2, 3, 1, 4, 2, 5, 6, 1, 7}[i] }),
			pageSize: 2,
			want:     []domain.MessageID{1000, 999, 998, 996, 994, 993, 991},
		},
		{
			name:     "one thread fills many batches",
			matches:  append(threadMatches(3000, func(i int) int { return 1 }), domain.MessageMatch{ID: -5000, ThreadID: 2}),
			pageSize: 5,
			want:     []domain.MessageID{1000, -5000},
		},
		{
			name:     "an exact page",
			matches:  threadMatches(4, func(i int) int { return i }),
			pageSize: 2,
			want:     []domain.MessageID{1000, 999, 998, 997},
		},
		{
			name:     "nothing",
			pageSize: 5,
			want:     nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			search := &fakeSearchStore{matches: tt.matches}
			got, _ := listAll(t, newService(search, &fakeMessageStore{}, &fakeSyncService{}), tt.pageSize)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestListThreadsPageTokens(t *testing.T) {
	search := &fakeSearchStore{matches: threadMatches(5, func(i int) int { return i })}
	service := newService(search, &fakeMessageStore{}, &fakeSyncService{})

	res, err := service.ListThreads(t.Context(), mail.ListThreadsParams{PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, "999", res.NextPageToken, "the token is the last row's message")

	res, err = service.ListThreads(t.Context(), mail.ListThreadsParams{PageSize: 2, PageToken: "999"})
	require.NoError(t, err)
	assert.Equal(t, "997", res.NextPageToken)
	assert.Equal(t, domain.MessageID(999), *search.filters[len(search.filters)-2].Cursor)

	res, err = service.ListThreads(t.Context(), mail.ListThreadsParams{PageSize: 2, PageToken: "997"})
	require.NoError(t, err)
	assert.Empty(t, res.NextPageToken)
	assert.Len(t, res.Threads, 1)

	_, err = service.ListThreads(t.Context(), mail.ListThreadsParams{PageToken: "abc"})
	assert.Equal(t, mail.ErrInvalidPageToken, err)

	_, err = service.ListThreads(t.Context(), mail.ListThreadsParams{PageSize: -1})
	assert.Equal(t, mail.ErrInvalidPageSize, err)
}

func TestListThreadsChecksEarlierPagesOncePerRound(t *testing.T) {
	// Thread 1 fills the batches after the first page, so the second page needs
	// several of them.
	search := &fakeSearchStore{matches: threadMatches(45, func(i int) int {
		switch {
		case i < 3:
			return 100 + i
		case i <= 30:
			return 1
		default:
			return i
		}
	})}
	service := newService(search, &fakeMessageStore{}, &fakeSyncService{})

	res, err := service.ListThreads(t.Context(), mail.ListThreadsParams{PageSize: 2})
	require.NoError(t, err)
	require.Equal(t, "999", res.NextPageToken)

	search.filters = nil
	res, err = service.ListThreads(t.Context(), mail.ListThreadsParams{PageSize: 2, PageToken: res.NextPageToken})
	require.NoError(t, err)
	assert.Equal(t, "997", res.NextPageToken)

	var probes []domain.SearchFilter
	for _, f := range search.filters {
		if f.ThreadIDs != nil {
			probes = append(probes, f)
		}
	}

	require.Len(t, search.filters, 5, "four batches and one check")
	require.Len(t, probes, 1)
	assert.Equal(t, domain.MessageID(999), *probes[0].Since)
	assert.Nil(t, probes[0].Cursor)

	want := []domain.ThreadID{102, 1}
	for thread := domain.ThreadID(31); thread < 45; thread++ {
		want = append(want, thread)
	}
	assert.Equal(t, want, probes[0].ThreadIDs)
}

func TestListThreadsPageSizes(t *testing.T) {
	for size, want := range map[int]int{0: 100, 1: 2, 2: 4, 200: 400, 5000: 400} {
		search := &fakeSearchStore{}
		_, err := newService(search, &fakeMessageStore{}, &fakeSyncService{}).ListThreads(t.Context(), mail.ListThreadsParams{PageSize: size})
		require.NoError(t, err)
		assert.Equal(t, want, search.filters[0].Limit, size)
	}
}

func TestListThreadsSearchesTheServers(t *testing.T) {
	syncService := &fakeSyncService{}
	service := newService(&fakeSearchStore{}, &fakeMessageStore{}, syncService)
	view := mail.View{Role: role(domain.MailboxRoleInbox)}

	_, err := service.ListThreads(t.Context(), mail.ListThreadsParams{View: view, Query: "from:lena hóa đơn", SearchServer: true})
	require.NoError(t, err)
	require.Len(t, syncService.searches, 1)
	assert.Equal(t, "from:lena hóa đơn", syncService.searches[0].Query)
	assert.Equal(t, domain.SearchFilter{
		Words:       []string{"hóa", "đơn"},
		ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnFrom, Word: "lena"}},
		Role:        role(domain.MailboxRoleInbox),
	}, syncService.searches[0].Filter)

	for _, params := range []mail.ListThreadsParams{
		{View: view, Query: "from:lena"},
		{View: view, Query: "from:lena", SearchServer: true, PageToken: "5"},
		{View: view, Query: "is:unread in:sent", SearchServer: true},
		{View: view, Query: "  ", SearchServer: true},
	} {
		_, err := service.ListThreads(t.Context(), params)
		require.NoError(t, err)
	}

	assert.Len(t, syncService.searches, 1, "only a first page with text asks the servers")
}

func TestListThreadsErrors(t *testing.T) {
	boom := errors.New("disk on fire")

	_, err := newService(&fakeSearchStore{err: boom}, &fakeMessageStore{}, &fakeSyncService{}).ListThreads(t.Context(), mail.ListThreadsParams{})
	require.ErrorIs(t, err, boom)
	assert.False(t, errors.As(err, new(*apperr.Error)))

	_, err = newService(&fakeSearchStore{}, &fakeMessageStore{err: boom}, &fakeSyncService{}).ListThreads(t.Context(), mail.ListThreadsParams{})
	require.ErrorIs(t, err, boom)
}

func threadMessage(id domain.MessageID, body bool) domain.ThreadMessage {
	m := domain.ThreadMessage{Message: domain.Message{ID: id, ThreadID: 7}}
	if body {
		m.Body = &domain.MessageBody{MessageID: id, Text: fmt.Sprint("body ", id)}
	}

	return m
}

func TestGetThread(t *testing.T) {
	t.Run("bodies stored", func(t *testing.T) {
		stored := []domain.ThreadMessage{threadMessage(1, true), threadMessage(2, true)}
		syncService := &fakeSyncService{}
		got, err := newService(&fakeSearchStore{}, &fakeMessageStore{threads: [][]domain.ThreadMessage{stored}}, syncService).GetThread(t.Context(), 7)
		require.NoError(t, err)
		assert.Equal(t, stored, got)
		assert.Empty(t, syncService.fetched)
	})

	t.Run("missing bodies are fetched", func(t *testing.T) {
		before := []domain.ThreadMessage{threadMessage(1, true), threadMessage(2, false)}
		after := []domain.ThreadMessage{threadMessage(1, true), threadMessage(2, true)}
		syncService := &fakeSyncService{}
		got, err := newService(&fakeSearchStore{}, &fakeMessageStore{threads: [][]domain.ThreadMessage{before, after}}, syncService).GetThread(t.Context(), 7)
		require.NoError(t, err)
		assert.Equal(t, after, got)
		assert.Equal(t, []domain.ThreadID{7}, syncService.fetched)
		assert.True(t, syncService.deadline, "the fetch has a time limit")
	})

	t.Run("a failed fetch returns the thread without them", func(t *testing.T) {
		before := []domain.ThreadMessage{threadMessage(1, false)}
		syncService := &fakeSyncService{fetchErr: errors.New("server is down")}
		got, err := newService(&fakeSearchStore{}, &fakeMessageStore{threads: [][]domain.ThreadMessage{before}}, syncService).GetThread(t.Context(), 7)
		require.NoError(t, err)
		assert.Equal(t, before, got)
	})

	t.Run("a thread gone during the fetch", func(t *testing.T) {
		syncService := &fakeSyncService{fetchErr: fmt.Errorf("get thread: %w", domain.ErrThreadNotFound)}
		_, err := newService(&fakeSearchStore{}, &fakeMessageStore{threads: [][]domain.ThreadMessage{{threadMessage(1, false)}}}, syncService).GetThread(t.Context(), 7)
		assert.Equal(t, mail.ErrThreadNotFound, err)
	})

	t.Run("a canceled request", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		syncService := &fakeSyncService{fetchErr: context.Canceled}
		_, err := newService(&fakeSearchStore{}, &fakeMessageStore{threads: [][]domain.ThreadMessage{{threadMessage(1, false)}}}, syncService).GetThread(ctx, 7)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("a missing thread", func(t *testing.T) {
		_, err := newService(&fakeSearchStore{}, &fakeMessageStore{err: fmt.Errorf("x: %w", domain.ErrThreadNotFound)}, &fakeSyncService{}).GetThread(t.Context(), 7)
		assert.Equal(t, mail.ErrThreadNotFound, err)
	})

	t.Run("an empty thread", func(t *testing.T) {
		_, err := newService(&fakeSearchStore{}, &fakeMessageStore{threads: [][]domain.ThreadMessage{{}}}, &fakeSyncService{}).GetThread(t.Context(), 7)
		assert.Equal(t, mail.ErrThreadNotFound, err)
	})

	t.Run("a store failure", func(t *testing.T) {
		boom := errors.New("disk on fire")
		_, err := newService(&fakeSearchStore{}, &fakeMessageStore{err: boom}, &fakeSyncService{}).GetThread(t.Context(), 7)
		require.ErrorIs(t, err, boom)
	})
}

// TestListThreadsOnTheStore pages through threads on a real database, where replies
// spread a thread over the whole mailbox, and checks that each thread shows once, at
// its newest match, newest first.
func TestListThreadsOnTheStore(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "inbie.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, sqlite.Migrate(ctx, db))

	accounts := sqlite.NewAccountStore(db, gen.Queries{})
	messages := sqlite.NewMessageStore(db, gen.Queries{})
	accountID, err := accounts.CreateAccount(ctx, domain.Account{Email: "me@stint.dev", IMAPHost: "imap.stint.dev", IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS, Username: "me", CreatedAt: time.Now()})
	require.NoError(t, err)

	threads := make([]domain.ThreadID, 12)
	for i := range threads {
		threads[i], err = messages.CreateThread(ctx, domain.Thread{AccountID: accountID})
		require.NoError(t, err)
	}

	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	newest := map[domain.ThreadID]domain.MessageID{}
	newestInvoice := map[domain.ThreadID]domain.MessageID{}
	for i := range 90 {
		thread := threads[(i*i+3*i)%len(threads)]
		subject := "lunch"
		if i%3 == 0 {
			subject = "invoice"
		}

		id, err := messages.CreateMessage(ctx, domain.Message{
			AccountID:  accountID,
			ThreadID:   thread,
			Subject:    subject,
			Addresses:  []domain.Address{{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co"}},
			LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox},
			ReceivedAt: base.Add(time.Duration(i) * time.Minute),
		})
		require.NoError(t, err)

		newest[thread] = id
		if subject == "invoice" {
			newestInvoice[thread] = id
		}
	}

	service := mail.New(slog.New(slog.NewTextHandler(io.Discard, nil)), sqlite.NewSearchStore(db), messages, sqlite.NewMailboxStore(db, gen.Queries{}), nil, nil, nil, nil, &fakeSyncService{})
	for _, tt := range []struct {
		query string
		want  map[domain.ThreadID]domain.MessageID
	}{
		{query: "", want: newest},
		{query: "invoice", want: newestInvoice},
		{query: "from:lena@nordicstudio.co", want: newest},
	} {
		for _, pageSize := range []int{1, 2, 5, 50} {
			var got []domain.ThreadSummary
			params := mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleInbox)}, Query: tt.query, PageSize: pageSize}
			for {
				res, err := service.ListThreads(ctx, params)
				require.NoError(t, err)
				got = append(got, res.Threads...)

				if res.NextPageToken == "" {
					break
				}

				params.PageToken = res.NextPageToken
			}

			var want []domain.MessageID
			for _, id := range tt.want {
				want = append(want, id)
			}
			slices.SortFunc(want, func(a, b domain.MessageID) int { return cmp.Compare(b, a) })

			gotIDs := make([]domain.MessageID, len(got))
			for i, summary := range got {
				gotIDs[i] = summary.MessageID
				assert.Equal(t, tt.want[summary.ID], summary.MessageID)
			}

			assert.Equal(t, want, gotIDs, "query %q, page size %d", tt.query, pageSize)
		}
	}
}
