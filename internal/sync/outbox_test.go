package sync_test

import (
	"context"
	"errors"
	"slices"
	gosync "sync"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap/imaptest"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
	"github.com/tuanvumaihuynh/inbie/internal/sync"
)

// fakeSMTP records the messages sync sends, and fails each send with the next of errs.
type fakeSMTP struct {
	mu   gosync.Mutex
	sent []smtp.SendParams
	errs []error
}

func (f *fakeSMTP) Send(_ context.Context, params smtp.SendParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.sent = append(f.sent, params)
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]

		return err
	}

	return nil
}

func (f *fakeSMTP) sends() []smtp.SendParams {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.sent)
}

const outboxRaw = "From: ana@stint.dev\r\nTo: bo@stint.dev\r\nSubject: Hi\r\nMessage-ID: <out1@stint.dev>\r\n\r\nHello\r\n"

func (h *harness) queue(t *testing.T, answers *domain.MessageID, sendAt time.Time) domain.OutboxID {
	t.Helper()

	id, err := h.outbox.CreateOutboxMessage(t.Context(), domain.OutboxMessage{
		AccountID:  h.account.ID,
		From:       h.account.Email,
		To:         []domain.Address{{Kind: domain.AddressKindTo, Email: "bo@stint.dev"}},
		Subject:    "Hi",
		Recipients: []string{"bo@stint.dev", "cy@stint.dev"},
		Raw:        []byte(outboxRaw),
		Answers:    answers,
		SendAt:     sendAt.UTC().Truncate(time.Millisecond),
	})
	require.NoError(t, err)

	return id
}

func (h *harness) outboxMessages(t *testing.T) []domain.OutboxMessage {
	t.Helper()

	messages, err := h.outbox.ListOutboxMessages(t.Context())
	require.NoError(t, err)

	return messages
}

func waitForOutbox(t *testing.T, sub *sync.Subscription) {
	t.Helper()

	deadline := time.After(waitFor)
	for {
		select {
		case <-sub.Ready():
			if sub.Take().Outbox {
				return
			}
		case <-deadline:
			t.Fatal("no outbox event")
		}
	}
}

func TestOutboxSendsAndFilesInSent(t *testing.T) {
	h := newHarness(t, []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Sent", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrSent}},
	})
	appendMessages(t, h.server, "INBOX", 0, 1)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	m, ok := h.messageAt(t, "INBOX", 1)
	require.True(t, ok)

	// A message waiting out the send delay stays until it is due.
	later := h.queue(t, nil, time.Now().Add(time.Hour))
	h.queue(t, &m.ID, time.Now().Add(-time.Second))
	service.OutboxChanged(h.account.ID)

	require.Eventually(t, func() bool {
		return len(h.outboxMessages(t)) == 1 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	assert.Equal(t, later, h.outboxMessages(t)[0].ID)
	assert.Equal(t, []smtp.SendParams{{
		Login: smtp.LoginParams{
			Server:   smtp.Server{Host: "smtp.stint.dev", Port: 465, Security: domain.SMTPSecurityTLS},
			Username: h.account.Username,
			Password: imaptest.Password,
		},
		From:       h.account.Email,
		Recipients: []string{"bo@stint.dev", "cy@stint.dev"},
		Message:    []byte(outboxRaw),
	}}, h.smtp.sends())

	status, err := h.server.User.Status("Sent", &goimap.StatusOptions{NumMessages: true, NumUnseen: true})
	require.NoError(t, err)
	assert.Equal(t, uint32(1), *status.NumMessages, "a server other than Gmail gets a copy in Sent")
	assert.Equal(t, uint32(0), *status.NumUnseen)

	answered, ok := h.messageAt(t, "INBOX", 1)
	require.True(t, ok)
	assert.True(t, answered.Flags.Answered)

	modify(t, h, "INBOX", func(c *imapclient.Client) {
		msgs, err := c.Fetch(goimap.UIDSetNum(1), &goimap.FetchOptions{Flags: true}).Collect()
		require.NoError(t, err)
		require.Len(t, msgs, 1)
		assert.Contains(t, msgs[0].Flags, goimap.FlagAnswered, "the reply marks the message it answers on the server")
	})
}

func TestOutboxRecordsFailures(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	h.smtp.errs = []error{
		errors.New("dial tcp: connection reset by peer"),
		&smtp.RefusedError{Code: 550, Text: "5.1.1 No such user"},
	}

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	retried := h.queue(t, nil, time.Now().Add(-time.Second))
	service.OutboxChanged(h.account.ID)
	require.Eventually(t, func() bool { return len(h.smtp.sends()) == 1 }, waitFor, 10*time.Millisecond)

	var waiting domain.OutboxMessage
	require.Eventually(t, func() bool {
		waiting = h.outboxMessages(t)[0]
		return waiting.Error != ""
	}, waitFor, 10*time.Millisecond)
	assert.Equal(t, retried, waiting.ID)
	assert.False(t, waiting.Failed, "a broken connection is tried again")
	assert.Nil(t, waiting.SendingAt)
	assert.WithinDuration(t, time.Now().Add(time.Minute), waiting.SendAt, 5*time.Second)

	// A message the server refuses fails for good.
	require.NoError(t, h.outbox.DeleteOutboxMessage(t.Context(), retried))
	refused := h.queue(t, nil, time.Now().Add(-time.Second))
	service.OutboxChanged(h.account.ID)

	var failed domain.OutboxMessage
	require.Eventually(t, func() bool {
		failed = h.outboxMessages(t)[0]
		return failed.Failed
	}, waitFor, 10*time.Millisecond)
	assert.Equal(t, refused, failed.ID)
	assert.Equal(t, "the SMTP server refused the message: 550 5.1.1 No such user", failed.Error)

	service.OutboxChanged(h.account.ID)
	waitForOutbox(t, sub)
	assert.Len(t, h.smtp.sends(), 2, "a failed message is not sent again")
}

func TestOutboxFailsInterruptedSends(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})

	// The core stopped while it sent this message.
	id := h.queue(t, nil, time.Now().Add(-time.Second))
	claimed, err := h.outbox.ClaimDueOutboxMessage(t.Context(), h.account.ID, time.Now())
	require.NoError(t, err)
	require.Equal(t, id, claimed.ID)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	messages := h.outboxMessages(t)
	require.Len(t, messages, 1)
	assert.True(t, messages[0].Failed)
	assert.Nil(t, messages[0].SendingAt)
	assert.Contains(t, messages[0].Error, "may have left")
	assert.Empty(t, h.smtp.sends(), "a message that may have left is not sent again")
}

func TestGmailOutboxLeavesSentToGmail(t *testing.T) {
	h := newHarness(t, nil)
	g := newFakeGmail()
	h.dialer = g

	require.NoError(t, h.accounts.DeleteAccount(t.Context(), h.account.ID))
	h.account.IMAPHost = domain.GmailIMAPHost
	h.account.SMTPHost = domain.GmailSMTPHost
	h.account.Email = "ana@gmail.com"

	var err error
	h.account.ID, err = h.accounts.CreateAccount(t.Context(), h.account)
	require.NoError(t, err)
	h.keychain.set(h.account.ID, "pass")

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	h.queue(t, nil, time.Now().Add(-time.Second))
	service.OutboxChanged(h.account.ID)

	require.Eventually(t, func() bool { return len(h.outboxMessages(t)) == 0 }, waitFor, 10*time.Millisecond)
	assert.Len(t, h.smtp.sends(), 1)
	assert.Empty(t, g.changes(), "Gmail files sent mail itself")
}
