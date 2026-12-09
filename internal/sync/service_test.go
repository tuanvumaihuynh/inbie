package sync_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"slices"
	gosync "sync"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/imap/imaptest"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/sync"
)

const waitFor = 20 * time.Second

type passwords struct {
	mu        gosync.Mutex
	passwords map[string]string
	refuse    bool
	reads     int
}

func (p *passwords) ReadPassword(account string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.reads++
	if p.refuse {
		return "", fmt.Errorf("read password of %s: %w", account, keychain.ErrRefused)
	}

	password, ok := p.passwords[account]
	if !ok {
		return "", fmt.Errorf("read password of %s: %w", account, keychain.ErrNotFound)
	}

	return password, nil
}

func (p *passwords) setRefuse(refuse bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.refuse = refuse
}

func (p *passwords) readCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.reads
}

func (p *passwords) set(id domain.AccountID, password string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.passwords[account.KeychainAccount(id)] = password
}

// countingStore counts the messages sync saves, and can cancel the sync after some
// batches, as if the process were killed.
type countingStore struct {
	*sqlite.MessageStore

	mu          gosync.Mutex
	saved       int
	batches     int
	cancelAfter int
	cancel      context.CancelFunc
}

func (s *countingStore) SaveMailboxMessages(ctx context.Context, mailbox domain.Mailbox, messages []domain.LocatedMessage) ([]domain.ThreadID, error) {
	threads, err := s.MessageStore.SaveMailboxMessages(ctx, mailbox, messages)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.saved += len(messages)
	s.batches++
	if s.cancel != nil && s.batches == s.cancelAfter {
		s.cancel()
	}

	return threads, nil
}

func (s *countingStore) savedMessages() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.saved
}

type harness struct {
	server    *imaptest.Server
	db        *sqlite.DB
	reader    *sql.DB
	accounts  *sqlite.AccountStore
	mailboxes *sqlite.MailboxStore
	messages  *sqlite.MessageStore
	search    *sqlite.SearchStore
	outbox    *sqlite.OutboxStore
	smtp      *fakeSMTP
	account   domain.Account
	keychain  *passwords
	dialer    sync.Dialer
}

func newHarness(t *testing.T, mailboxes []goimap.ListData) *harness {
	t.Helper()

	server := imaptest.Start(t, imaptest.Options{Mailboxes: mailboxes})
	for _, mb := range mailboxes {
		if mb.Mailbox != "INBOX" {
			require.NoError(t, server.User.Create(mb.Mailbox, nil))
		}
	}

	path := filepath.Join(t.TempDir(), "inbie.db")
	db, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, sqlite.Migrate(t.Context(), db))

	reader, err := sql.Open("sqlite", "file:"+path+"?_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, reader.Close()) })

	h := &harness{
		server:    server,
		db:        db,
		reader:    reader,
		accounts:  sqlite.NewAccountStore(db, gen.Queries{}),
		mailboxes: sqlite.NewMailboxStore(db, gen.Queries{}),
		messages:  sqlite.NewMessageStore(db, gen.Queries{}),
		search:    sqlite.NewSearchStore(db),
		outbox:    sqlite.NewOutboxStore(db, gen.Queries{}),
		smtp:      &fakeSMTP{},
	}

	h.account = domain.Account{
		Email:        imaptest.User,
		IMAPHost:     server.Server.Host,
		IMAPPort:     server.Server.Port,
		IMAPSecurity: server.Server.Security,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Username:     imaptest.User,
		CreatedAt:    time.Now().UTC().Truncate(time.Millisecond),
	}
	h.account.ID, err = h.accounts.CreateAccount(t.Context(), h.account)
	require.NoError(t, err)

	h.keychain = &passwords{passwords: map[string]string{}}
	h.keychain.set(h.account.ID, imaptest.Password)

	dialer, err := imap.NewDialer(imap.TLSConfig(server.TLSConfig))
	require.NoError(t, err)
	h.dialer = sync.IMAPDialer{Dialer: dialer}

	return h
}

func testConfig(t *testing.T) sync.Config {
	t.Helper()

	return sync.Config{
		HeaderBatchSize: 100,
		PollInterval:    time.Minute,
		BodyLimit:       sync.DefaultBodyLimit,
		MinRetryDelay:   10 * time.Millisecond,
		MaxRetryDelay:   100 * time.Millisecond,
		AttachmentDir:   filepath.Join(t.TempDir(), "attachments"),
	}
}

// start runs a sync service until the test ends or the returned stop is called.
func (h *harness) start(t *testing.T, ctx context.Context, cfg sync.Config, messages sync.MessageStore) (*sync.Service, func()) {
	t.Helper()

	require.NoError(t, cfg.Validate())

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := sync.New(cfg, logger, h.accounts, h.mailboxes, messages, h.outbox, h.keychain, h.dialer, h.smtp)

	done := make(chan error, 1)
	go func() {
		done <- service.Run(ctx)
	}()

	var once gosync.Once
	stop := func() {
		once.Do(func() {
			service.Stop()
			select {
			case err := <-done:
				require.NoError(t, err)
			case <-time.After(waitFor):
				t.Fatal("sync did not stop")
			}
		})
	}
	t.Cleanup(stop)

	return service, stop
}

func (h *harness) count(t *testing.T, query string, args ...any) int {
	t.Helper()

	var n int
	require.NoError(t, h.reader.QueryRowContext(t.Context(), query, args...).Scan(&n))

	return n
}

func (h *harness) mailbox(t *testing.T, path string) domain.Mailbox {
	t.Helper()

	mailboxes, err := h.mailboxes.ListMailboxesByAccount(t.Context(), h.account.ID)
	require.NoError(t, err)
	for _, mb := range mailboxes {
		if mb.Path == path {
			return mb
		}
	}

	t.Fatalf("no mailbox %s", path)

	return domain.Mailbox{}
}

func (h *harness) messageAt(t *testing.T, path string, uid int64) (domain.Message, bool) {
	t.Helper()

	id, err := h.messages.GetMessageIDByLocation(t.Context(), h.mailbox(t, path).ID, uid)
	if err != nil {
		require.ErrorIs(t, err, domain.ErrLocationNotFound)

		return domain.Message{}, false
	}

	m, err := h.messages.GetMessageByID(t.Context(), id)
	require.NoError(t, err)

	return m, true
}

func (h *harness) searchWords(t *testing.T, words ...string) []domain.MessageID {
	t.Helper()

	matches, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{Words: words, Anywhere: true, Limit: 50})
	require.NoError(t, err)

	ids := make([]domain.MessageID, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}

	return ids
}

// waitForPhase waits until sub reports phase for the account.
func waitForPhase(t *testing.T, sub *sync.Subscription, phase sync.Phase) []sync.Progress {
	t.Helper()

	var seen []sync.Progress
	deadline := time.After(waitFor)
	for {
		select {
		case <-sub.Ready():
			events := sub.Take()
			seen = append(seen, events.Progress...)
			for _, p := range events.Progress {
				if p.Phase == phase {
					return seen
				}
			}
		case <-deadline:
			t.Fatalf("no progress with phase %d, saw %+v", phase, seen)
		}
	}
}

var receivedBase = time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)

// testMessage is message i of a mailbox: each odd message replies to the one before.
func testMessage(i int) []byte {
	headers := fmt.Sprintf("From: Sender %d <sender%d@stint.dev>\r\nTo: ana@stint.dev\r\nSubject: Message %d\r\nMessage-ID: <m%d@stint.dev>\r\n", i, i%7, i, i)
	if i%2 == 1 {
		headers += fmt.Sprintf("In-Reply-To: <m%d@stint.dev>\r\nReferences: <m%d@stint.dev>\r\n", i-1, i-1)
	}

	return []byte(headers + "Content-Type: text/plain; charset=utf-8\r\n\r\nbodyword" + fmt.Sprint(i) + " common text\r\n")
}

func appendMessages(t *testing.T, server *imaptest.Server, mailbox string, from, to int) {
	t.Helper()

	for i := from; i < to; i++ {
		server.Append(t, mailbox, testMessage(i), receivedBase.Add(time.Duration(i)*time.Minute))
	}
}

func TestFirstSyncResumesAndSearches(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	appendMessages(t, h.server, "INBOX", 0, 1000)

	// The first run stops after three batches, as if killed.
	ctx, cancel := context.WithCancel(t.Context())
	first := &countingStore{MessageStore: h.messages, cancelAfter: 3, cancel: cancel}
	_, stop := h.start(t, ctx, testConfig(t), first)
	<-ctx.Done()
	stop()

	assert.Equal(t, 300, h.count(t, `SELECT count(*) FROM messages`))
	assert.Equal(t, 701, h.count(t, `SELECT min(uid) FROM locations`), "newest first")
	inbox := h.mailbox(t, "INBOX")
	require.NotNil(t, inbox.OldestSyncedUID)
	assert.Equal(t, int64(701), *inbox.OldestSyncedUID)
	assert.Nil(t, inbox.SyncedAt)

	second := &countingStore{MessageStore: h.messages}
	service, _ := h.start(t, t.Context(), testConfig(t), second)
	sub := service.Subscribe(t.Context())
	progress := waitForPhase(t, sub, sync.PhaseIdle)

	assert.Equal(t, 700, second.savedMessages(), "the second run fetches only what the first did not")
	assert.Equal(t, 1000, h.count(t, `SELECT count(*) FROM messages`))
	assert.Equal(t, 1000, h.count(t, `SELECT count(DISTINCT message_id) FROM messages`))
	assert.Equal(t, 1000, h.count(t, `SELECT count(*) FROM locations`))
	assert.Equal(t, 1000, h.count(t, `SELECT count(*) FROM message_bodies`))
	assert.NotNil(t, h.mailbox(t, "INBOX").SyncedAt)

	sawHeaders, sawBodies := false, false
	for _, p := range progress {
		switch p.Phase {
		case sync.PhaseHeaders:
			assert.LessOrEqual(t, p.Done, p.Total)
			sawHeaders = sawHeaders || (p.Done >= 300 && p.Done < 1000 && p.Total == 1000)
		case sync.PhaseBodies:
			assert.LessOrEqual(t, p.Done, p.Total)
			sawBodies = true
		}
	}
	assert.True(t, sawHeaders, "headers progress counts the stored messages")
	assert.True(t, sawBodies)

	assert.Len(t, h.searchWords(t, "Message"), 50)
	ids := h.searchWords(t, "bodyword417")
	require.Len(t, ids, 1, "bodies are fetched and indexed")
	m, err := h.messages.GetMessageByID(t.Context(), ids[0])
	require.NoError(t, err)
	assert.Equal(t, "Message 417", m.Subject)
	assert.Equal(t, receivedBase.Add(417*time.Minute), m.ReceivedAt)

	parent, ok := h.messageAt(t, "INBOX", 417)
	require.True(t, ok)
	reply, ok := h.messageAt(t, "INBOX", 418)
	require.True(t, ok)
	assert.Equal(t, parent.ThreadID, reply.ThreadID, "a reply joins its parent's thread")
	other, ok := h.messageAt(t, "INBOX", 419)
	require.True(t, ok)
	assert.NotEqual(t, parent.ThreadID, other.ThreadID)
}

func modify(t *testing.T, h *harness, mailbox string, f func(c *imapclient.Client)) {
	t.Helper()

	c, err := imapclient.DialTLS(fmt.Sprintf("%s:%d", h.server.Server.Host, h.server.Server.Port), &imapclient.Options{TLSConfig: h.server.TLSConfig})
	require.NoError(t, err)
	defer c.Close()

	require.NoError(t, c.Login(imaptest.User, imaptest.Password).Wait())
	_, err = c.Select(mailbox, nil).Wait()
	require.NoError(t, err)

	f(c)

	require.NoError(t, c.Logout().Wait())
}

func TestSyncFollowsServerChanges(t *testing.T) {
	h := newHarness(t, []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Archive", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrArchive}},
		{Mailbox: "Junk", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrJunk}},
		{Mailbox: "Parent", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrNoSelect}},
	})
	appendMessages(t, h.server, "INBOX", 0, 5)
	appendMessages(t, h.server, "Archive", 100, 103)
	appendMessages(t, h.server, "Junk", 200, 202)

	cfg := testConfig(t)
	cfg.PollInterval = 200 * time.Millisecond
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	assert.Equal(t, 10, h.count(t, `SELECT count(*) FROM messages`))
	assert.Equal(t, 3, h.count(t, `SELECT count(*) FROM mailboxes`), "junk is synced, a parent that holds no mail is not")
	assert.Equal(t, "junk", string(*h.mailbox(t, "Junk").Role))
	assert.Equal(t, "archive", string(*h.mailbox(t, "Archive").Role))

	inboxMessage, ok := h.messageAt(t, "INBOX", 1)
	require.True(t, ok)
	assert.False(t, inboxMessage.Flags.Seen)

	modify(t, h, "INBOX", func(c *imapclient.Client) {
		require.NoError(t, c.Store(goimap.UIDSetNum(1), &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Flags: []goimap.Flag{goimap.FlagSeen, goimap.FlagFlagged}}, nil).Close())
		require.NoError(t, c.Store(goimap.UIDSetNum(2), &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Flags: []goimap.Flag{goimap.FlagDeleted}}, nil).Close())
		require.NoError(t, c.Expunge().Close())
	})
	appendMessages(t, h.server, "INBOX", 5, 6)

	var changed []domain.ThreadID
	require.Eventually(t, func() bool {
		select {
		case <-sub.Ready():
			changed = append(changed, sub.Take().Threads...)
		default:
		}

		m, ok := h.messageAt(t, "INBOX", 1)
		_, deleted := h.messageAt(t, "INBOX", 2)
		_, added := h.messageAt(t, "INBOX", 6)

		return ok && m.Flags == domain.MessageFlags{Seen: true, Flagged: true} && !deleted && added
	}, waitFor, 20*time.Millisecond)

	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM messages WHERE subject = 'Message 1'`), "the expunged message is gone")
	assert.Equal(t, 5, h.count(t, `SELECT count(*) FROM messages WHERE rowid IN (SELECT message_rowid FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id WHERE mb.path = 'INBOX')`))
	assert.NotEmpty(t, changed)

	// The archive is deleted and made again, so its UIDVALIDITY changes.
	oldValidity := h.mailbox(t, "Archive").UIDValidity
	require.NoError(t, h.server.User.Delete("Archive"))
	require.NoError(t, h.server.User.Create("Archive", nil))
	appendMessages(t, h.server, "Archive", 300, 302)

	require.Eventually(t, func() bool {
		return h.mailbox(t, "Archive").UIDValidity != oldValidity && h.mailbox(t, "Archive").SyncedAt != nil &&
			h.count(t, `SELECT count(*) FROM locations WHERE mailbox_id = ?`, h.mailbox(t, "Archive").ID) == 2
	}, waitFor, 20*time.Millisecond)

	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM messages WHERE subject IN ('Message 100', 'Message 101', 'Message 102')`))
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM messages WHERE subject IN ('Message 300', 'Message 301')`))
	assert.Equal(t, 9, h.count(t, `SELECT count(*) FROM messages`))
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM threads WHERE id NOT IN (SELECT thread_id FROM messages)`))

	// The archive disappears from the server.
	h.server.SetMailboxes([]goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	require.Eventually(t, func() bool {
		return h.count(t, `SELECT count(*) FROM mailboxes`) == 1 && h.count(t, `SELECT count(*) FROM messages`) == 5
	}, waitFor, 20*time.Millisecond)
}

func TestBodiesDecodeEachMessageOnItsOwn(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})

	// Both messages keep their text in part 1, so they are fetched together, the newer
	// first.
	plain := "From: bo@stint.dev\r\nSubject: Plain\r\nContent-Type: text/plain; charset=us-ascii\r\n\r\nplainword here\r\n"
	encoded := "From: cy@stint.dev\r\nSubject: Encoded\r\nContent-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\nPeace, joy=C2=A0and a ve=\r\nry long line=0A\r\n"
	h.server.Append(t, "INBOX", []byte(encoded), receivedBase)
	h.server.Append(t, "INBOX", []byte(plain), receivedBase.Add(time.Minute))

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	m, ok := h.messageAt(t, "INBOX", 1)
	require.True(t, ok)

	var text string
	require.NoError(t, h.reader.QueryRowContext(t.Context(), `SELECT text FROM message_bodies WHERE message_rowid = ?`, m.ID).Scan(&text))
	assert.Equal(t, "Peace, joy\u00a0and a very long line", text)
}

func TestIdlePicksUpNewMail(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	appendMessages(t, h.server, "INBOX", 0, 2)

	cfg := testConfig(t)
	cfg.PollInterval = time.Hour
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	appendMessages(t, h.server, "INBOX", 2, 3)
	require.Eventually(t, func() bool {
		_, ok := h.messageAt(t, "INBOX", 3)
		return ok
	}, 5*time.Second, 20*time.Millisecond, "IDLE reports new mail long before the poll")
}

func TestAccountsAddedAndRemoved(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	appendMessages(t, h.server, "INBOX", 0, 3)
	require.NoError(t, h.accounts.DeleteAccount(t.Context(), h.account.ID))

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())

	var err error
	h.account.Email = "second@stint.dev"
	h.account.ID, err = h.accounts.CreateAccount(t.Context(), h.account)
	require.NoError(t, err)
	h.keychain.set(h.account.ID, imaptest.Password)

	service.AccountsChanged()
	progress := waitForPhase(t, sub, sync.PhaseIdle)
	assert.Equal(t, h.account.ID, progress[len(progress)-1].AccountID)
	assert.Equal(t, 3, h.count(t, `SELECT count(*) FROM messages`))

	require.NoError(t, h.accounts.DeleteAccount(t.Context(), h.account.ID))
	service.AccountsChanged()

	require.Eventually(t, func() bool {
		next := service.Subscribe(t.Context()).Take()
		return len(next.Progress) == 0
	}, waitFor, 20*time.Millisecond, "a removed account's sync stops")
}

func TestWrongPasswordReportsAndRetries(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	h.keychain.set(h.account.ID, "wrong")

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())

	require.Eventually(t, func() bool {
		<-sub.Ready()
		for _, p := range sub.Take().Progress {
			if p.Phase == sync.PhaseConnecting && p.Err != "" {
				return true
			}
		}

		return false
	}, waitFor, time.Millisecond)

	h.keychain.set(h.account.ID, imaptest.Password)
	waitForPhase(t, sub, sync.PhaseIdle)
}

// waitForStatus waits for a status event of the harness's account in state, and returns
// the states seen on the way.
func waitForStatus(t *testing.T, sub *sync.Subscription, state domain.SyncState) (domain.AccountStatus, []domain.SyncState) {
	t.Helper()

	var seen []domain.SyncState
	deadline := time.After(waitFor)
	for {
		select {
		case <-sub.Ready():
			for _, st := range sub.Take().Statuses {
				seen = append(seen, st.State)
				if st.State == state {
					return st, seen
				}
			}
		case <-deadline:
			t.Fatalf("no status %s, saw %v", state, seen)
		}
	}
}

func TestAuthFailureWaitsForRestart(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	h.keychain.set(h.account.ID, "wrong")

	cfg := testConfig(t)
	cfg.MaxRetryDelay = time.Hour
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())

	status, _ := waitForStatus(t, sub, domain.SyncStateAuthFailed)
	assert.Equal(t, domain.AccountStatus{
		AccountID: h.account.ID,
		State:     domain.SyncStateAuthFailed,
		Message:   "The mail server refused the username or password.",
	}, status)
	assert.Equal(t, status, service.AccountStatus(h.account.ID))

	h.keychain.set(h.account.ID, imaptest.Password)
	service.RestartAccount(h.account.ID)

	status, seen := waitForStatus(t, sub, domain.SyncStateOK)
	assert.Equal(t, domain.AccountStatus{AccountID: h.account.ID, State: domain.SyncStateOK}, status)
	assert.Equal(t, domain.SyncStateSyncing, seen[0], "the restart clears the failure at once")
	assert.Equal(t, status, service.AccountStatus(h.account.ID))
}

func TestMissingPasswordIsAuthFailure(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	h.keychain.passwords = map[string]string{}

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())

	status, _ := waitForStatus(t, sub, domain.SyncStateAuthFailed)
	assert.Equal(t, "Inbie has no password for this account. Sign in again.", status.Message)
}

func TestRefusedKeychainWaitsForRestart(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	appendMessages(t, h.server, "INBOX", 0, 2)
	h.keychain.setRefuse(true)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())

	status, _ := waitForStatus(t, sub, domain.SyncStateAuthFailed)
	assert.Equal(t, domain.AccountStatus{
		AccountID: h.account.ID,
		State:     domain.SyncStateAuthFailed,
		Message:   "macOS did not let Inbie read this account's password from the keychain. Enter the password again.",
	}, status)

	require.Never(t, func() bool {
		return h.keychain.readCount() > 1
	}, 500*time.Millisecond, 10*time.Millisecond, "a refused keychain is asked once until a restart")

	h.keychain.setRefuse(false)
	service.RestartAccount(h.account.ID)

	status, _ = waitForStatus(t, sub, domain.SyncStateOK)
	assert.Equal(t, domain.AccountStatus{AccountID: h.account.ID, State: domain.SyncStateOK}, status)
	assert.Greater(t, h.keychain.readCount(), 1)
}

func TestUnreachableServerIsConnectionError(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())

	require.NoError(t, h.accounts.DeleteAccount(t.Context(), h.account.ID))
	h.account.IMAPHost = "127.0.0.1"
	h.account.IMAPPort = port
	h.account.ID, err = h.accounts.CreateAccount(t.Context(), h.account)
	require.NoError(t, err)
	h.keychain.set(h.account.ID, imaptest.Password)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())

	status, _ := waitForStatus(t, sub, domain.SyncStateConnectionError)
	assert.Equal(t, "Inbie can't reach 127.0.0.1. Check your internet connection and the server name.", status.Message)
}

func TestAccountStatusBeforeStart(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	service := sync.New(testConfig(t), slog.New(slog.NewTextHandler(io.Discard, nil)), h.accounts, h.mailboxes, h.messages, h.outbox, h.keychain, h.dialer, h.smtp)

	assert.Equal(t, domain.AccountStatus{AccountID: 9, State: domain.SyncStateSyncing}, service.AccountStatus(9))
	service.RestartAccount(9)
}

func TestFetchThreadBodies(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	appendMessages(t, h.server, "INBOX", 0, 4)

	cfg := testConfig(t)
	cfg.BodyLimit = 0
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM message_bodies`), "the body limit stops the background fetch")

	m, ok := h.messageAt(t, "INBOX", 2)
	require.True(t, ok)
	require.NoError(t, service.FetchThreadBodies(t.Context(), m.ThreadID))
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM message_bodies`), "the thread's two messages")

	body, err := h.messages.GetMessageBody(t.Context(), m.ID)
	require.NoError(t, err)
	assert.Equal(t, "bodyword1 common text", body.Text)

	require.ErrorIs(t, service.FetchThreadBodies(t.Context(), 9999), domain.ErrThreadNotFound)
}

func TestServerSearch(t *testing.T) {
	h := newHarness(t, []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Sent", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrSent}},
		{Mailbox: "Trash", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrTrash}},
	})
	appendMessages(t, h.server, "INBOX", 0, 20)
	h.server.Append(t, "Sent", testMessage(20), receivedBase)
	h.server.Append(t, "Trash", testMessage(21), receivedBase)

	cfg := testConfig(t)
	cfg.BodyLimit = 0
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)
	sub.Take()
	require.Zero(t, h.count(t, `SELECT count(*) FROM message_bodies`))

	fifth, ok := h.messageAt(t, "INBOX", 6)
	require.True(t, ok)

	service.SearchServer(sync.SearchServerParams{Filter: domain.SearchFilter{Words: []string{"bodyword5"}}})
	assert.Equal(t, []domain.ThreadID{fifth.ThreadID}, waitForThreads(t, sub))
	assert.Equal(t, 1, h.count(t, `SELECT count(*) FROM message_bodies`))
	assert.Equal(t, []domain.MessageID{fifth.ID}, h.searchWords(t, "bodyword5"), "the fetched body is searchable")

	// The view's role picks the mailbox; the trash joins only when asked for.
	sent := domain.MailboxRoleSent
	service.SearchServer(sync.SearchServerParams{Filter: domain.SearchFilter{Words: []string{"common"}, Role: &sent}})
	waitForThreads(t, sub)
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM message_bodies`))

	service.SearchServer(sync.SearchServerParams{Filter: domain.SearchFilter{Words: []string{"bodyword21"}}})
	service.SearchServer(sync.SearchServerParams{Filter: domain.SearchFilter{Words: []string{"bodyword21"}, Anywhere: true}})
	waitForThreads(t, sub)
	assert.Equal(t, 3, h.count(t, `SELECT count(*) FROM message_bodies`))
}

func TestServerSearchAfterStop(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	service, stop := h.start(t, t.Context(), testConfig(t), h.messages)
	stop()

	service.SearchServer(sync.SearchServerParams{Filter: domain.SearchFilter{Words: []string{"x"}}})
}

func TestNewInboxMailArrives(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	appendMessages(t, h.server, "INBOX", 0, 2)

	cfg := testConfig(t)
	cfg.PollInterval = time.Hour
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())

	// What the first sync finds is not news.
	var arrivals []domain.Arrival
	deadline := time.After(waitFor)
	for idle := false; !idle; {
		select {
		case <-sub.Ready():
			events := sub.Take()
			arrivals = append(arrivals, events.Arrivals...)
			idle = slices.ContainsFunc(events.Progress, func(p sync.Progress) bool { return p.Phase == sync.PhaseIdle })
		case <-deadline:
			t.Fatal("the first sync did not finish")
		}
	}

	require.Empty(t, arrivals)

	appendMessages(t, h.server, "INBOX", 2, 3)
	deadline = time.After(waitFor)
	for len(arrivals) == 0 {
		select {
		case <-sub.Ready():
			arrivals = append(arrivals, sub.Take().Arrivals...)
		case <-deadline:
			t.Fatal("no arrival for new mail")
		}
	}

	require.Len(t, arrivals, 1)
	m, ok := h.messageAt(t, "INBOX", 3)
	require.True(t, ok)
	require.Equal(t, h.account.ID, arrivals[0].AccountID)
	require.Equal(t, m.ThreadID, arrivals[0].ThreadID)
	require.Equal(t, "Message 2", arrivals[0].Subject)
	require.Equal(t, "sender2@stint.dev", arrivals[0].From.Email)
	require.Equal(t, "Sender 2", arrivals[0].From.Name)
}
