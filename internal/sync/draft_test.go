package sync_test

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap/imaptest"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/sync"
)

type noConfig struct{}

func (noConfig) Current() (config.Config, []config.Problem) {
	return config.Config{}, nil
}

// serverDrafts returns the text of each message in the server's Drafts mailbox, by UID.
func serverDrafts(t *testing.T, h *harness) map[goimap.UID]string {
	t.Helper()

	drafts := map[goimap.UID]string{}
	modify(t, h, "Drafts", func(c *imapclient.Client) {
		msgs, err := c.Fetch(goimap.UIDSet{goimap.UIDRange{Start: 1}}, &goimap.FetchOptions{
			UID:         true,
			Flags:       true,
			BodySection: []*goimap.FetchItemBodySection{{}},
		}).Collect()
		require.NoError(t, err)

		for _, m := range msgs {
			assert.Contains(t, m.Flags, goimap.FlagDraft)
			for _, data := range m.BodySection {
				drafts[m.UID] = string(data.Bytes)
			}
		}
	})

	return drafts
}

func TestDraftsReachTheServer(t *testing.T) {
	h := newHarness(t, []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Drafts", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrDrafts}},
		{Mailbox: "Sent", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrSent}},
	})

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	service.SetDraftUploadDelay(50 * time.Millisecond)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mailService := mail.New(logger, h.search, h.messages, h.mailboxes, h.accounts, h.outbox, nil, noConfig{}, service)
	ctx := t.Context()

	plan := filepath.Join(t.TempDir(), "plan.txt")
	require.NoError(t, os.WriteFile(plan, []byte("the plan"), 0o600))

	save := func(id *domain.MessageID, body string, attachments ...mail.OutgoingAttachment) domain.MessageID {
		t.Helper()

		draft, err := mailService.SaveDraft(ctx, mail.SaveDraftParams{
			DraftID:     id,
			Kind:        mail.SendKindNew,
			From:        h.account.Email,
			To:          []domain.Address{{Email: "bo@stint.dev"}},
			Subject:     "Plan",
			Body:        body,
			Attachments: attachments,
		})
		require.NoError(t, err)

		return draft.Draft.ID
	}

	drafted := func(text string) func() bool {
		return func() bool {
			drafts := serverDrafts(t, h)
			for _, raw := range drafts {
				return len(drafts) == 1 && strings.Contains(raw, text)
			}

			return false
		}
	}

	// Two quick saves reach the server as one draft.
	id := save(nil, "first words", mail.OutgoingAttachment{Path: plan})
	require.Equal(t, id, save(&id, "second words", mail.OutgoingAttachment{MessageID: &id, Part: "2"}))
	require.Eventually(t, drafted("second words"), waitFor, 20*time.Millisecond)
	status, err := h.server.User.Status("Drafts", &goimap.StatusOptions{UIDNext: true})
	require.NoError(t, err)
	assert.Equal(t, goimap.UID(2), status.UIDNext, "one append for both saves")

	located := func() int {
		return h.count(t, `SELECT count(*) FROM locations WHERE message_rowid = ? AND uid > 0`, id)
	}
	require.Eventually(t, func() bool { return located() == 1 }, waitFor, 10*time.Millisecond)
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM locations WHERE message_rowid = ? AND uid < 0`, id), "the placeholder gives way to the server's UID")

	// A save after the upload replaces the server's copy.
	require.Equal(t, id, save(&id, "third words", mail.OutgoingAttachment{MessageID: &id, Part: "2"}))
	require.Eventually(t, drafted("third words"), waitFor, 20*time.Millisecond)
	require.Eventually(t, func() bool {
		return located() == 1 && h.count(t, `SELECT count(*) FROM draft_removals`) == 0
	}, waitFor, 10*time.Millisecond)

	for _, raw := range serverDrafts(t, h) {
		assert.Contains(t, raw, "plan.txt", "the attachment stays with the draft")
	}

	drafts, err := h.search.SearchMessages(ctx, domain.SearchFilter{Role: new(domain.MailboxRoleDrafts), Limit: 10})
	require.NoError(t, err)
	require.Len(t, drafts, 1, "one draft here too")
	assert.Equal(t, id, drafts[0].ID)

	got, err := mailService.GetDraft(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "third words", got.Body)
	assert.Equal(t, "Plan", got.Subject)
	require.Len(t, got.Attachments, 1)
	assert.Equal(t, "plan.txt", got.Attachments[0].Name)

	// Sending from the draft deletes it here and on the server.
	_, err = mailService.Send(ctx, mail.SendParams{
		Kind:        mail.SendKindNew,
		From:        h.account.Email,
		To:          []domain.Address{{Email: "bo@stint.dev"}},
		Subject:     "Plan",
		Body:        "third words",
		Attachments: []mail.OutgoingAttachment{{MessageID: &id, Part: "2"}},
		DraftID:     &id,
	})
	require.NoError(t, err)

	_, err = mailService.GetDraft(ctx, id)
	require.ErrorIs(t, err, mail.ErrDraftNotFound)
	require.Eventually(t, func() bool { return len(serverDrafts(t, h)) == 0 }, waitFor, 20*time.Millisecond)
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM messages WHERE rowid = ?`, id))
}

func TestFolderNamedDraftsKeepsTheDrafts(t *testing.T) {
	h := newHarness(t, []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Drafts", Delim: '/'},
	})

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	waitForPhase(t, service.Subscribe(t.Context()), sync.PhaseIdle)

	assert.Equal(t, new(domain.MailboxRoleDrafts), h.mailbox(t, "Drafts").Role, "a server that marks no Drafts mailbox")
}

func TestGmailDraftFoundLateKeepsItsID(t *testing.T) {
	h := newHarness(t, nil)
	g := newFakeGmail()
	g.mailboxes = append(g.mailboxes, &fakeMailbox{path: "[Gmail]/Drafts", role: role(domain.MailboxRoleDrafts), uidValidity: 1, uidNext: 1})
	h.dialer = g
	g.add("[Gmail]/All Mail", 1, 10, `\Inbox`)

	require.NoError(t, h.accounts.DeleteAccount(t.Context(), h.account.ID))
	h.account.IMAPHost = domain.GmailIMAPHost
	var err error
	h.account.ID, err = h.accounts.CreateAccount(t.Context(), h.account)
	require.NoError(t, err)
	h.keychain.set(h.account.ID, imaptest.Password)

	cfg := testConfig(t)
	cfg.PollInterval = 20 * time.Millisecond
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	service.SetDraftUploadDelay(10 * time.Millisecond)
	waitForPhase(t, service.Subscribe(t.Context()), sync.PhaseIdle)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mailService := mail.New(logger, h.search, h.messages, h.mailboxes, h.accounts, h.outbox, nil, noConfig{}, service)
	ctx := t.Context()

	answered, ok := h.messageAt(t, "[Gmail]/All Mail", 1)
	require.True(t, ok)
	require.Eventually(t, func() bool { return h.count(t, `SELECT count(*) FROM message_bodies`) == 1 }, waitFor, 10*time.Millisecond)

	save := func(id *domain.MessageID, body string) domain.MessageID {
		t.Helper()

		draft, err := mailService.SaveDraft(ctx, mail.SaveDraftParams{
			DraftID:   id,
			Kind:      mail.SendKindForward,
			MessageID: &answered.ID,
			From:      h.account.Email,
			To:        []domain.Address{{Email: "bo@stint.dev"}},
			Subject:   "Fwd: Plan",
			Body:      body,
		})
		require.NoError(t, err)

		return draft.Draft.ID
	}

	// The upload goes up, but All Mail does not show it yet.
	id := save(nil, "first words")
	require.Eventually(t, func() bool {
		return h.count(t, `SELECT count(*) FROM drafts WHERE raw IS NULL`) == 1
	}, waitFor, 10*time.Millisecond)
	waitRound := func() {
		t.Helper()

		since := g.currentModSeq()
		g.add("INBOX", 99, 99)
		require.Eventually(t, func() bool { return h.mailbox(t, "[Gmail]/All Mail").HighestModSeq > since }, waitFor, 10*time.Millisecond)
	}
	waitRound()
	assert.Equal(t, 1, h.count(t, `SELECT count(*) FROM locations WHERE message_rowid = ? AND uid < 0`, id), "listed until the copy is found")

	// All Mail shows the copy: the draft takes its place and keeps what it answers.
	header := g.mailbox("[Gmail]/Drafts").messages[0].header
	require.NotEmpty(t, header)
	g.mu.Lock()
	g.modSeq++
	all := g.mailbox("[Gmail]/All Mail")
	all.messages = append(all.messages, &fakeMessage{uid: all.uidNext, msgID: 50, thrID: 10, labels: []string{`\Draft`}, modSeq: g.modSeq, subject: "Fwd: Plan", header: header})
	all.uidNext++
	g.mu.Unlock()

	require.Eventually(t, func() bool {
		return h.count(t, `SELECT count(*) FROM locations WHERE message_rowid = ? AND uid > 0`, id) == 1
	}, waitFor, 10*time.Millisecond)
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM locations WHERE message_rowid = ? AND uid < 0`, id))
	assert.Equal(t, 1, h.count(t, `SELECT count(*) FROM messages WHERE gmail_message_id = 50`))

	got, err := mailService.GetDraft(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, domain.Draft{ID: id, AccountID: h.account.ID, Kind: domain.DraftKindForward, Answers: &answered.ID}, got.Draft)

	// A refused removal of the old version stays queued until the server takes it.
	g.mu.Lock()
	g.expungeErr = &goimap.Error{Type: goimap.StatusResponseTypeNo, Text: "try later"}
	g.mu.Unlock()
	require.Equal(t, id, save(&id, "second words"))
	require.Eventually(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()

		return g.expunges > 0
	}, waitFor, 10*time.Millisecond)
	waitRound()
	assert.Equal(t, 1, h.count(t, `SELECT count(*) FROM draft_removals`))

	g.mu.Lock()
	g.expungeErr = nil
	g.mu.Unlock()
	require.Eventually(t, func() bool { return h.count(t, `SELECT count(*) FROM draft_removals`) == 0 }, waitFor, 10*time.Millisecond)
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range g.mailbox("[Gmail]/Drafts").messages {
		assert.NotEqual(t, header, m.header, "the old version is gone")
	}
}
