package sync_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	gosync "sync"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
	"github.com/tuanvumaihuynh/inbie/internal/sync"
)

type fakeMessage struct {
	uid     uint32
	msgID   int64
	thrID   int64
	labels  []string
	flags   domain.MessageFlags
	modSeq  uint64
	subject string
	// header is the Message-ID, without angle brackets.
	header string
}

type fakeMailbox struct {
	path        string
	role        *domain.MailboxRole
	uidValidity uint32
	uidNext     uint32
	messages    []*fakeMessage
}

// fakeGmail is a Gmail account in memory: it has Gmail's message, thread and label
// items, and CONDSTORE, which the in-memory IMAP server lacks.
type fakeGmail struct {
	mu        gosync.Mutex
	mailboxes []*fakeMailbox
	hidden    map[string]bool
	modSeq    uint64
	// searches are the server searches, as "mailbox: query".
	searches []string
	// stores are the writes, as "mailbox [uids] flag=value" or "mailbox [uids] -> dest".
	stores []string
	woken  chan struct{}
	// expungeErr is what an expunge returns; nil deletes the messages.
	expungeErr error
	expunges   int
}

func ptr[T any](v T) *T {
	return &v
}

func role(r domain.MailboxRole) *domain.MailboxRole {
	return &r
}

func newFakeGmail() *fakeGmail {
	return &fakeGmail{
		mailboxes: []*fakeMailbox{
			{path: "INBOX", role: role(domain.MailboxRoleInbox), uidValidity: 1, uidNext: 1},
			{path: "[Gmail]/All Mail", role: role(domain.MailboxRoleAll), uidValidity: 1, uidNext: 1},
			{path: "[Gmail]/Sent Mail", role: role(domain.MailboxRoleSent), uidValidity: 1, uidNext: 1},
			{path: "[Gmail]/Trash", role: role(domain.MailboxRoleTrash), uidValidity: 1, uidNext: 1},
		},
		hidden: map[string]bool{},
		modSeq: 100,
		woken:  make(chan struct{}, 1),
	}
}

func (g *fakeGmail) Dial(context.Context, imap.Server) (sync.IMAPClient, error) {
	return &fakeClient{g: g}, nil
}

func (g *fakeGmail) mailbox(path string) *fakeMailbox {
	for _, mb := range g.mailboxes {
		if mb.path == path {
			return mb
		}
	}

	return nil
}

func (g *fakeGmail) add(path string, msgID, thrID int64, labels ...string) uint32 {
	g.mu.Lock()
	defer g.mu.Unlock()

	mb := g.mailbox(path)
	g.modSeq++
	m := &fakeMessage{uid: mb.uidNext, msgID: msgID, thrID: thrID, labels: labels, modSeq: g.modSeq, subject: fmt.Sprintf("Gmail %d", msgID)}
	mb.uidNext++
	mb.messages = append(mb.messages, m)

	return m.uid
}

func (g *fakeGmail) remove(path string, msgID int64) {
	g.mu.Lock()
	defer g.mu.Unlock()

	mb := g.mailbox(path)
	mb.messages = slices.DeleteFunc(mb.messages, func(m *fakeMessage) bool { return m.msgID == msgID })
}

func (g *fakeGmail) setLabels(path string, msgID int64, labels ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.modSeq++
	for _, m := range g.mailbox(path).messages {
		if m.msgID == msgID {
			m.labels = labels
			m.modSeq = g.modSeq
		}
	}
}

func (g *fakeGmail) currentModSeq() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()

	return int64(g.modSeq)
}

func (g *fakeGmail) hide(path string, hidden bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.hidden[path] = hidden
}

type fakeClient struct {
	g        *fakeGmail
	selected *fakeMailbox
}

func (c *fakeClient) Login(context.Context, string, string) error { return nil }
func (c *fakeClient) SupportsGmail() bool                         { return true }
func (c *fakeClient) SupportsIdle() bool                          { return true }
func (c *fakeClient) Logout(context.Context) error                { return nil }
func (c *fakeClient) Close() error                                { return nil }

func (c *fakeClient) ListMailboxes(context.Context) ([]imap.Mailbox, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	var list []imap.Mailbox
	for _, mb := range c.g.mailboxes {
		if !c.g.hidden[mb.path] {
			list = append(list, imap.Mailbox{Path: mb.path, Role: mb.role})
		}
	}

	return list, nil
}

func (c *fakeClient) ExamineMailbox(_ context.Context, path string) (imap.MailboxState, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	mb := c.g.mailbox(path)
	if mb == nil || c.g.hidden[path] {
		return imap.MailboxState{}, fmt.Errorf("no mailbox %s", path)
	}

	c.selected = mb

	return imap.MailboxState{
		UIDValidity:   mb.uidValidity,
		UIDNext:       mb.uidNext,
		HighestModSeq: c.g.modSeq,
		NumMessages:   uint32(len(mb.messages)),
	}, nil
}

func (c *fakeClient) SearchUIDs(_ context.Context, from uint32) ([]uint32, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	var uids []uint32
	for _, m := range c.selected.messages {
		if m.uid >= from {
			uids = append(uids, m.uid)
		}
	}

	return uids, nil
}

// SearchMessages matches the raw query against the subjects, as X-GM-RAW would.
func (c *fakeClient) SearchMessages(_ context.Context, query imap.SearchQuery) ([]uint32, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	c.g.searches = append(c.g.searches, c.selected.path+": "+query.Raw)

	var uids []uint32
	for _, m := range c.selected.messages {
		if strings.Contains(strings.ToLower(m.subject), strings.ToLower(query.Raw)) {
			uids = append(uids, m.uid)
		}
	}

	return uids, nil
}

var gmailReceived = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

var textPart = mime.Part{Path: []int{1}, MediaType: "text/plain", Params: map[string]string{"charset": "utf-8"}}

func (c *fakeClient) FetchHeaders(_ context.Context, uids []uint32) ([]imap.MessageHeader, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	var headers []imap.MessageHeader
	for _, m := range c.selected.messages {
		if !slices.Contains(uids, m.uid) {
			continue
		}

		headers = append(headers, imap.MessageHeader{
			UID:          m.uid,
			Flags:        m.flags,
			InternalDate: gmailReceived.Add(time.Duration(m.msgID) * time.Minute),
			Size:         100,
			Envelope: mime.Envelope{
				Subject:   m.subject,
				From:      []mime.Address{{Name: "Lena", Email: "lena@nordicstudio.co"}},
				To:        []mime.Address{{Email: "ana@gmail.com"}},
				MessageID: m.header,
			},
			Structure: textPart,
			Gmail:     &imap.GmailItems{MessageID: m.msgID, ThreadID: m.thrID, Labels: slices.Clone(m.labels)},
		})
	}

	return headers, nil
}

func (c *fakeClient) FetchFlags(_ context.Context, changedSince uint64) ([]imap.MessageFlags, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	var flags []imap.MessageFlags
	for _, m := range c.selected.messages {
		if m.modSeq > changedSince {
			flags = append(flags, imap.MessageFlags{UID: m.uid, Flags: m.flags, GmailLabels: append([]string{}, m.labels...)})
		}
	}

	return flags, nil
}

func (c *fakeClient) FetchStructures(_ context.Context, uids []uint32) (map[uint32]mime.Part, error) {
	structures := map[uint32]mime.Part{}
	for _, uid := range uids {
		structures[uid] = textPart
	}

	return structures, nil
}

func (c *fakeClient) FetchParts(_ context.Context, params imap.FetchPartsParams) (map[uint32][][]byte, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	parts := map[uint32][][]byte{}
	for _, m := range c.selected.messages {
		if slices.Contains(params.UIDs, m.uid) {
			parts[m.uid] = [][]byte{[]byte(fmt.Sprintf("gmailbody%d", m.msgID))}
		}
	}

	return parts, nil
}

func (c *fakeClient) WritePart(_ context.Context, params imap.WritePartParams) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	m := c.message(params.UID)
	if m == nil {
		return imap.ErrPartNotFound
	}

	_, err := fmt.Fprintf(params.Writer, "gmailbody%d", m.msgID)

	return err
}

func (c *fakeClient) Idle(ctx context.Context, timeout time.Duration) error {
	c.g.mu.Lock()
	woken := c.g.woken
	c.g.mu.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-woken:
		return nil
	case <-time.After(timeout):
		return nil
	}
}

func (c *fakeClient) Wake() {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	select {
	case c.g.woken <- struct{}{}:
	default:
	}
}

func (c *fakeClient) SelectMailbox(_ context.Context, path string) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	mb := c.g.mailbox(path)
	if mb == nil {
		return &goimap.Error{Type: goimap.StatusResponseTypeNo, Text: "no mailbox " + path}
	}

	c.selected = mb

	return nil
}

func (c *fakeClient) message(uid uint32) *fakeMessage {
	for _, m := range c.selected.messages {
		if m.uid == uid {
			return m
		}
	}

	return nil
}

func (c *fakeClient) StoreFlag(_ context.Context, params imap.StoreFlagParams) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	c.g.stores = append(c.g.stores, fmt.Sprintf("%s %v %s=%v", c.selected.path, params.UIDs, params.Flag, params.Value))
	c.g.modSeq++
	for _, uid := range params.UIDs {
		if m := c.message(uid); m != nil {
			switch params.Flag {
			case goimap.FlagSeen:
				m.flags.Seen = params.Value
			case goimap.FlagFlagged:
				m.flags.Flagged = params.Value
			case goimap.FlagAnswered:
				m.flags.Answered = params.Value
			}

			m.modSeq = c.g.modSeq
		}
	}

	return nil
}

func (c *fakeClient) StoreGmailLabel(_ context.Context, params imap.StoreGmailLabelParams) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	c.g.stores = append(c.g.stores, fmt.Sprintf("%s %v %s=%v", c.selected.path, params.UIDs, params.Label, params.Value))
	c.g.modSeq++
	for _, uid := range params.UIDs {
		if m := c.message(uid); m != nil {
			m.labels = slices.DeleteFunc(m.labels, func(l string) bool { return l == params.Label })
			if params.Value {
				m.labels = append(m.labels, params.Label)
			}

			m.modSeq = c.g.modSeq
		}
	}

	return nil
}

func (c *fakeClient) MoveMessages(_ context.Context, uids []uint32, dest string) (imap.MoveResult, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	to := c.g.mailbox(dest)
	if to == nil {
		return imap.MoveResult{}, &goimap.Error{Type: goimap.StatusResponseTypeNo, Text: "no mailbox " + dest}
	}

	c.g.stores = append(c.g.stores, fmt.Sprintf("%s %v -> %s", c.selected.path, uids, dest))
	result := imap.MoveResult{UIDValidity: to.uidValidity, UIDs: map[uint32]uint32{}}
	for _, uid := range uids {
		m := c.message(uid)
		if m == nil {
			continue
		}

		c.selected.messages = slices.DeleteFunc(c.selected.messages, func(x *fakeMessage) bool { return x == m })
		c.g.modSeq++
		moved := *m
		moved.uid, moved.modSeq = to.uidNext, c.g.modSeq
		to.uidNext++
		to.messages = append(to.messages, &moved)
		result.UIDs[uid] = moved.uid
	}

	return result, nil
}

func (c *fakeClient) CreateMailbox(_ context.Context, path string) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	if c.g.mailbox(path) != nil {
		return &goimap.Error{Type: goimap.StatusResponseTypeNo, Text: "exists"}
	}

	c.g.mailboxes = append(c.g.mailboxes, &fakeMailbox{path: path, uidValidity: 1, uidNext: 1})

	return nil
}

func (c *fakeClient) AppendMessage(_ context.Context, params imap.AppendParams) (imap.AppendResult, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	c.g.stores = append(c.g.stores, "append "+params.Path)
	mb := c.g.mailbox(params.Path)
	if mb == nil {
		return imap.AppendResult{}, nil
	}

	header := ""
	if _, rest, ok := strings.Cut(string(params.Raw), "Message-Id: <"); ok {
		header, _, _ = strings.Cut(rest, ">")
	}

	c.g.modSeq++
	mb.messages = append(mb.messages, &fakeMessage{uid: mb.uidNext, header: header, modSeq: c.g.modSeq})
	mb.uidNext++

	return imap.AppendResult{}, nil
}

// SearchMessageID finds the messages of the selected mailbox with the Message-ID.
func (c *fakeClient) SearchMessageID(_ context.Context, messageID string) ([]uint32, error) {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	var uids []uint32
	for _, m := range c.selected.messages {
		if m.header == messageID {
			uids = append(uids, m.uid)
		}
	}

	return uids, nil
}

func (c *fakeClient) ExpungeMessages(_ context.Context, uids []uint32) error {
	c.g.mu.Lock()
	defer c.g.mu.Unlock()

	c.g.expunges++
	if c.g.expungeErr != nil {
		return c.g.expungeErr
	}

	c.selected.messages = slices.DeleteFunc(c.selected.messages, func(m *fakeMessage) bool { return slices.Contains(uids, m.uid) })

	return nil
}

func (g *fakeGmail) changes() []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.stores)
}

func (g *fakeGmail) find(path string, msgID int64) *fakeMessage {
	g.mu.Lock()
	defer g.mu.Unlock()

	for _, m := range g.mailbox(path).messages {
		if m.msgID == msgID {
			c := *m
			c.labels = slices.Clone(m.labels)

			return &c
		}
	}

	return nil
}

func TestGmailSync(t *testing.T) {
	h := newHarness(t, nil)
	g := newFakeGmail()
	h.dialer = g

	// The inbox and Sent show the same mail as All Mail; only All Mail and Trash sync.
	g.add("INBOX", 1, 10, `\Inbox`)
	g.add("[Gmail]/All Mail", 1, 10, `\Inbox`, `\Important`)
	g.add("[Gmail]/All Mail", 2, 10, `\Sent`)
	g.add("[Gmail]/All Mail", 3, 11)
	g.add("[Gmail]/Trash", 4, 12)

	cfg := testConfig(t)
	cfg.PollInterval = 20 * time.Millisecond
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM mailboxes`))
	assert.Equal(t, 4, h.count(t, `SELECT count(*) FROM messages`))

	first, ok := h.messageAt(t, "[Gmail]/All Mail", 1)
	require.True(t, ok)
	second, ok := h.messageAt(t, "[Gmail]/All Mail", 2)
	require.True(t, ok)
	assert.Equal(t, first.ThreadID, second.ThreadID, "one Gmail thread ID, one thread")
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleInbox}, first.LabelRoles)
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleSent}, second.LabelRoles)
	assert.Equal(t, ptr(int64(1)), first.GmailMessageID)

	inbox, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{Role: role(domain.MailboxRoleInbox), Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []domain.MessageMatch{{ID: first.ID, ThreadID: first.ThreadID}}, inbox)

	// A label-only change shows through CONDSTORE.
	g.setLabels("[Gmail]/All Mail", 3, `\Inbox`)
	require.Eventually(t, func() bool {
		m, ok := h.messageAt(t, "[Gmail]/All Mail", 3)
		return ok && slices.Equal(m.LabelRoles, []domain.MailboxRole{domain.MailboxRoleInbox})
	}, waitFor, 10*time.Millisecond)
	assert.Equal(t, g.currentModSeq(), h.mailbox(t, "[Gmail]/All Mail").HighestModSeq)

	require.Eventually(t, func() bool {
		return h.count(t, `SELECT count(*) FROM message_bodies`) == 4
	}, waitFor, 10*time.Millisecond)

	// The first message moves to the trash: the same row, with its body, changes place.
	trashUID := g.add("[Gmail]/Trash", 1, 10)
	g.remove("[Gmail]/All Mail", 1)
	require.Eventually(t, func() bool {
		_, inAll := h.messageAt(t, "[Gmail]/All Mail", 1)
		_, inTrash := h.messageAt(t, "[Gmail]/Trash", int64(trashUID))
		return !inAll && inTrash
	}, waitFor, 10*time.Millisecond)

	moved, _ := h.messageAt(t, "[Gmail]/Trash", int64(trashUID))
	assert.Equal(t, first.ID, moved.ID)
	assert.Empty(t, moved.LabelRoles)
	body, err := h.messages.GetMessageBody(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, "gmailbody1", body.Text)
	assert.Equal(t, 4, h.count(t, `SELECT count(*) FROM messages`))

	// Hiding Trash pauses the account and keeps its mail.
	g.hide("[Gmail]/Trash", true)
	progress := waitForPhase(t, sub, sync.PhasePaused)
	assert.Contains(t, progress[len(progress)-1].Err, "Trash")
	assert.Equal(t, 4, h.count(t, `SELECT count(*) FROM messages`))
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM mailboxes`))

	g.hide("[Gmail]/Trash", false)
	waitForPhase(t, sub, sync.PhaseIdle)

	// Mail deleted for good leaves.
	g.remove("[Gmail]/All Mail", 3)
	require.Eventually(t, func() bool {
		return h.count(t, `SELECT count(*) FROM messages`) == 3
	}, waitFor, 10*time.Millisecond)
}

func (g *fakeGmail) searched() []string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.searches)
}

func TestGmailServerSearch(t *testing.T) {
	h := newHarness(t, nil)
	g := newFakeGmail()
	h.dialer = g

	g.add("[Gmail]/All Mail", 1, 10, `\Inbox`)
	g.add("[Gmail]/All Mail", 2, 10)
	g.add("[Gmail]/All Mail", 3, 11)
	g.add("[Gmail]/Trash", 4, 12)

	cfg := testConfig(t)
	cfg.BodyLimit = 0
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)
	sub.Take()
	require.Zero(t, h.count(t, `SELECT count(*) FROM message_bodies`), "no body under a limit of 0")

	first, _ := h.messageAt(t, "[Gmail]/All Mail", 1)
	third, _ := h.messageAt(t, "[Gmail]/All Mail", 3)

	// Subjects are "Gmail <id>"; the query matches messages 1 and 3 and the one in the
	// trash, which is left out.
	service.SearchServer(sync.SearchServerParams{Query: "gmail", Filter: domain.SearchFilter{Words: []string{"gmail"}}})
	threads := waitForThreads(t, sub)
	assert.ElementsMatch(t, []domain.ThreadID{first.ThreadID, third.ThreadID}, threads)
	assert.Equal(t, 3, h.count(t, `SELECT count(*) FROM message_bodies`))
	assert.Equal(t, []string{"[Gmail]/All Mail: gmail"}, g.searched())

	trashed, _ := h.messageAt(t, "[Gmail]/Trash", 1)
	service.SearchServer(sync.SearchServerParams{Query: "gmail 4", Filter: domain.SearchFilter{Anywhere: true}})
	assert.Equal(t, []domain.ThreadID{trashed.ThreadID}, waitForThreads(t, sub))
	assert.Equal(t, 4, h.count(t, `SELECT count(*) FROM message_bodies`))
	assert.ElementsMatch(t, []string{"[Gmail]/All Mail: gmail", "[Gmail]/All Mail: gmail 4", "[Gmail]/Trash: gmail 4"}, g.searched())
}

// waitForThreads waits until sub reports changed threads.
func waitForThreads(t *testing.T, sub *sync.Subscription) []domain.ThreadID {
	t.Helper()

	deadline := time.After(waitFor)
	for {
		select {
		case <-sub.Ready():
			if events := sub.Take(); len(events.Threads) > 0 {
				return events.Threads
			}
		case <-deadline:
			t.Fatal("no changed threads")
		}
	}
}
