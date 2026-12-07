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
	mailService := mail.New(logger, h.search, h.messages, h.mailboxes, h.accounts, h.outbox, noConfig{}, service)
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
