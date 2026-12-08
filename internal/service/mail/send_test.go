package mail_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gomail "github.com/emersion/go-message/mail"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
)

type sendMessages struct {
	mail.MessageStore

	messages map[domain.MessageID]domain.Message
	bodies   map[domain.MessageID]domain.MessageBody
	received map[string]domain.AccountID
}

func (f *sendMessages) GetLatestReceivingAccountID(_ context.Context, email string) (domain.AccountID, error) {
	id, ok := f.received[email]
	if !ok {
		return 0, domain.ErrNoMailReceivedAt
	}

	return id, nil
}

func (f *sendMessages) GetMessageByID(_ context.Context, id domain.MessageID) (domain.Message, error) {
	m, ok := f.messages[id]
	if !ok {
		return domain.Message{}, domain.ErrMessageNotFound
	}

	return m, nil
}

func (f *sendMessages) GetMessageBody(_ context.Context, id domain.MessageID) (domain.MessageBody, error) {
	b, ok := f.bodies[id]
	if !ok {
		return domain.MessageBody{}, domain.ErrMessageBodyNotFound
	}

	return b, nil
}

type fakeAccounts struct {
	accounts []domain.Account
}

func (f *fakeAccounts) ListAccounts(context.Context) ([]domain.Account, error) {
	return f.accounts, nil
}

type fakeOutbox struct {
	created   []domain.OutboxMessage
	deleted   []domain.OutboxID
	deleteErr error
}

func (f *fakeOutbox) CreateOutboxMessage(_ context.Context, message domain.OutboxMessage) (domain.OutboxID, error) {
	f.created = append(f.created, message)

	return domain.OutboxID(len(f.created)), nil
}

func (f *fakeOutbox) ListOutboxMessages(context.Context) ([]domain.OutboxMessage, error) {
	return f.created, nil
}

func (f *fakeOutbox) DeleteWaitingOutboxMessage(_ context.Context, id domain.OutboxID) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}

	f.deleted = append(f.deleted, id)

	return nil
}

type fakeConfig struct {
	cfg config.Config
}

func (f *fakeConfig) Current() (config.Config, []config.Problem) {
	return f.cfg, nil
}

var sendNow = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

type sendFixture struct {
	accounts *fakeAccounts
	messages *sendMessages
	outbox   *fakeOutbox
	config   *fakeConfig
	sync     *fakeSyncService
	service  *mail.Service
}

func newSendFixture() *sendFixture {
	f := &sendFixture{
		messages: &sendMessages{
			messages: map[domain.MessageID]domain.Message{},
			bodies:   map[domain.MessageID]domain.MessageBody{},
			received: map[string]domain.AccountID{},
		},
		outbox: &fakeOutbox{},
		config: &fakeConfig{},
		sync:   &fakeSyncService{fetchErr: errors.New("offline")},
	}
	f.accounts = &fakeAccounts{accounts: []domain.Account{
		{ID: 1, Email: "ana@stint.dev", SMTPHost: "smtp.stint.dev", SMTPPort: 465, SMTPSecurity: domain.SMTPSecurityTLS},
		{ID: 2, Email: "ana@old.dev"},
		{ID: 3, Email: "cy@stint.dev", SMTPHost: "smtp.stint.dev", SMTPPort: 465, SMTPSecurity: domain.SMTPSecurityTLS},
	}}
	f.service = mail.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, f.messages, nil, f.accounts, f.outbox, nil, f.config, f.sync)
	f.service.SetClock(func() time.Time { return sendNow }, time.UTC)

	return f
}

// earlier is message 7 of account 1: Bo's mail about lunch, delivered to deliveredTo.
func (f *sendFixture) earlier(deliveredTo string) domain.MessageID {
	header := "lunch-1@stint.dev"
	sentAt := time.Date(2026, 11, 30, 9, 15, 0, 0, time.UTC)
	f.messages.messages[7] = domain.Message{
		ID:              7,
		AccountID:       1,
		ThreadID:        70,
		MessageIDHeader: &header,
		References:      []string{"plan-1@stint.dev"},
		Subject:         "Re: Lunch",
		Addresses: []domain.Address{
			{Kind: domain.AddressKindFrom, Name: "Bo", Email: "bo@stint.dev"},
			{Kind: domain.AddressKindTo, Email: "ana@stint.dev"},
			{Kind: domain.AddressKindCc, Email: "cy@stint.dev"},
			{Kind: domain.AddressKindDeliveredTo, Email: deliveredTo},
		},
		SentAt:     &sentAt,
		ReceivedAt: sentAt.Add(time.Minute),
	}
	f.messages.bodies[7] = domain.MessageBody{MessageID: 7, Text: "Noon?\n\nBo\n"}

	return 7
}

type parsed struct {
	header gomail.Header
	body   string
}

func parse(t *testing.T, raw []byte) parsed {
	t.Helper()

	r, err := gomail.CreateReader(bytes.NewReader(raw))
	require.NoError(t, err)

	part, err := r.NextPart()
	require.NoError(t, err)

	body, err := io.ReadAll(part.Body)
	require.NoError(t, err)

	return parsed{header: r.Header, body: string(body)}
}

func TestSendNewMessage(t *testing.T) {
	f := newSendFixture()
	delay := 5
	f.config.cfg.SendDelay = &delay

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:    mail.SendKindNew,
		From:    " ANA@stint.dev ",
		To:      []domain.Address{{Kind: domain.AddressKindTo, Name: "Bo", Email: "bo@stint.dev"}},
		Cc:      []domain.Address{{Kind: domain.AddressKindCc, Email: "Bo@stint.dev"}},
		Bcc:     []domain.Address{{Kind: domain.AddressKindBcc, Email: "dee@stint.dev"}},
		Subject: " Plans ",
		Body:    "Lunch at noon?\nAna",
	})
	require.NoError(t, err)

	assert.Equal(t, domain.OutboxID(1), message.ID)
	assert.Equal(t, domain.AccountID(1), message.AccountID)
	assert.Equal(t, "ana@stint.dev", message.From)
	assert.Equal(t, "Plans", message.Subject)
	assert.Equal(t, []string{"bo@stint.dev", "dee@stint.dev"}, message.Recipients, "each address once, Bcc included")
	assert.Equal(t, sendNow.Add(5*time.Second), message.SendAt)
	assert.Nil(t, message.Answers)
	assert.Equal(t, []domain.AccountID{1}, f.sync.outbox)

	m := parse(t, message.Raw)
	assert.Equal(t, "Lunch at noon?\r\nAna", m.body)
	assert.Equal(t, "Plans", m.header.Get("Subject"))
	assert.Equal(t, "<ana@stint.dev>", m.header.Get("From"))
	assert.Equal(t, `"Bo" <bo@stint.dev>`, m.header.Get("To"))
	assert.Empty(t, m.header.Get("Bcc"), "Bcc never goes in the header")
	assert.Empty(t, m.header.Get("In-Reply-To"))
	id, err := m.header.MessageID()
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(id, "@stint.dev"), id)
	date, err := m.header.Date()
	require.NoError(t, err)
	assert.True(t, sendNow.Equal(date))
}

func TestSendUsesTheDefaultDelay(t *testing.T) {
	f := newSendFixture()

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind: mail.SendKindNew,
		From: "ana@stint.dev",
		To:   []domain.Address{{Email: "bo@stint.dev"}},
	})
	require.NoError(t, err)
	assert.Equal(t, sendNow.Add(config.DefaultSendDelay), message.SendAt)
}

func TestSendReplyQuotesTheMessage(t *testing.T) {
	f := newSendFixture()
	id := f.earlier("Ana+lists@stint.dev")

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:      mail.SendKindReply,
		MessageID: &id,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "bo@stint.dev"}},
		Body:      "Yes.\n",
	})
	require.NoError(t, err)
	assert.Equal(t, &id, message.Answers)
	assert.Equal(t, "Re: Lunch", message.Subject, "a reply keeps one Re:")

	m := parse(t, message.Raw)
	assert.Equal(t, "<lunch-1@stint.dev>", m.header.Get("In-Reply-To"))
	refs, err := m.header.MsgIDList("References")
	require.NoError(t, err)
	assert.Equal(t, []string{"plan-1@stint.dev", "lunch-1@stint.dev"}, refs)
	assert.Equal(t, strings.Join([]string{
		"Yes.",
		"",
		"On Mon, Nov 30, 2026 at 09:15, Bo <bo@stint.dev> wrote:",
		"> Noon?",
		">",
		"> Bo",
		"",
	}, "\r\n"), m.body)
}

func TestSendForwardPassesTheMessageOn(t *testing.T) {
	f := newSendFixture()
	id := f.earlier("someone@else.dev")

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:      mail.SendKindForward,
		MessageID: &id,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "dee@stint.dev"}},
		Body:      "FYI",
	})
	require.NoError(t, err, "a forward may pass on mail that came to an alias")
	assert.Nil(t, message.Answers, "a forward does not mark the message answered")
	assert.Equal(t, "Fwd: Lunch", message.Subject)

	m := parse(t, message.Raw)
	assert.Equal(t, strings.Join([]string{
		"FYI",
		"",
		"---------- Forwarded message ---------",
		"From: Bo <bo@stint.dev>",
		"Date: Mon, Nov 30, 2026 at 09:15",
		"Subject: Re: Lunch",
		"To: ana@stint.dev",
		"Cc: cy@stint.dev",
		"",
		"Noon?",
		"",
		"Bo",
		"",
	}, "\r\n"), m.body)
}

func TestSendQuotesWithoutTheBodyWhenItCannotBeHad(t *testing.T) {
	f := newSendFixture()
	id := f.earlier("ana@stint.dev")
	delete(f.messages.bodies, id)

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:      mail.SendKindReply,
		MessageID: &id,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "bo@stint.dev"}},
		Subject:   "Lunch",
		Body:      "Yes.",
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{70}, f.sync.fetched, "the body is fetched first")
	assert.True(t, f.sync.deadline)
	assert.Equal(t, "Lunch", message.Subject, "a given subject stays")
	assert.Equal(t, "Yes.\r\n\r\nOn Mon, Nov 30, 2026 at 09:15, Bo <bo@stint.dev> wrote:\r\n>\r\n", parse(t, message.Raw).body)
}

func TestSendPicksTheSendingAccount(t *testing.T) {
	spaces := map[string]config.Space{
		"work":     {ID: "work", Color: "blue", Aliases: []string{"hello@app1.com", "*@app2.com"}},
		"personal": {ID: "personal", Color: "green", Aliases: []string{"me@app2.com", "*@old.dev"}},
	}
	to := []domain.Address{{Email: "bo@stint.dev"}}

	tests := []struct {
		name     string
		params   func(earlier domain.MessageID) mail.SendParams
		received map[string]domain.AccountID
		accounts int
		account  domain.AccountID
		from     string
		err      error
	}{
		{
			name: "a reply from the Space address it was delivered to",
			params: func(id domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindReply, MessageID: &id, From: "Hello@App1.com", To: to}
			},
			account: 1,
			from:    "hello@app1.com",
		},
		{
			name: "a reply from the account's own address",
			params: func(id domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindReply, MessageID: &id, From: "ana@stint.dev", To: to}
			},
			account: 1,
			from:    "ana@stint.dev",
		},
		{
			name: "a forward from another address a Space covers",
			params: func(id domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindForward, MessageID: &id, From: "x@app2.com", To: to}
			},
			received: map[string]domain.AccountID{"x@app2.com": 3},
			account:  1,
			from:     "x@app2.com",
		},
		{
			name: "a new message from an address that received mail",
			params: func(domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindNew, From: "x@app2.com", To: to}
			},
			received: map[string]domain.AccountID{"x@app2.com": 3},
			account:  3,
			from:     "x@app2.com",
		},
		{
			name: "a new message from a Space address with one account",
			params: func(domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindNew, From: "new@app2.com", To: to}
			},
			accounts: 1,
			account:  1,
			from:     "new@app2.com",
		},
		{
			name: "a new message from a Space address no account received mail at",
			params: func(domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindNew, From: "new@app2.com", To: to}
			},
			err: mail.ErrNoAccountForAlias,
		},
		{
			name: "a new message from an address no Space covers",
			params: func(domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindNew, From: "hello@stint.dev", To: to}
			},
			received: map[string]domain.AccountID{"hello@stint.dev": 1},
			err:      mail.ErrSendFromAlias,
		},
		{
			name: "a reply from a Space's pattern",
			params: func(id domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindReply, MessageID: &id, From: "*@app2.com", To: to}
			},
			err: mail.ErrSendFromAlias,
		},
		{
			name: "a reply from an address no Space covers",
			params: func(id domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindReply, MessageID: &id, From: "hello@app3.com", To: to}
			},
			err: mail.ErrSendFromAlias,
		},
		{
			name: "a From that is not a whole address",
			params: func(domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindNew, From: "Hi <x@app2.com>", To: to}
			},
			received: map[string]domain.AccountID{"x@app2.com": 3},
			err:      mail.ErrSendFromAlias,
		},
		{
			name: "a reply from another account's own address",
			params: func(id domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindReply, MessageID: &id, From: "cy@stint.dev", To: to}
			},
			err: mail.ErrSendFromOtherAccount,
		},
		{
			name: "a new message through an account without SMTP",
			params: func(domain.MessageID) mail.SendParams {
				return mail.SendParams{Kind: mail.SendKindNew, From: "me@app2.com", To: to}
			},
			received: map[string]domain.AccountID{"me@app2.com": 2},
			err:      mail.ErrNoSMTPServer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSendFixture()
			f.config.cfg.Spaces = spaces
			if tt.received != nil {
				f.messages.received = tt.received
			}

			if tt.accounts > 0 {
				f.accounts.accounts = f.accounts.accounts[:tt.accounts]
			}

			id := f.earlier("hello@app1.com")

			message, err := f.service.Send(t.Context(), tt.params(id))
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
				assert.Empty(t, f.outbox.created)
				assert.Empty(t, f.sync.outbox)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.account, message.AccountID)
			assert.Equal(t, []domain.AccountID{tt.account}, f.sync.outbox)

			accountEmail := map[domain.AccountID]string{1: "ana@stint.dev", 3: "cy@stint.dev"}[tt.account]
			assert.Equal(t, accountEmail, message.From, "the envelope sender is the account's own address")

			m := parse(t, message.Raw)
			assert.Equal(t, "<"+tt.from+">", m.header.Get("From"))
			msgID, err := m.header.MessageID()
			require.NoError(t, err)
			assert.True(t, strings.HasSuffix(msgID, "@stint.dev"), msgID)
		})
	}
}

func TestSendRejectsBadParams(t *testing.T) {
	missing := domain.MessageID(99)
	to := []domain.Address{{Email: "bo@stint.dev"}}

	tests := []struct {
		name   string
		params mail.SendParams
		err    error
		text   string
	}{
		{name: "no kind", params: mail.SendParams{From: "ana@stint.dev", To: to}, err: mail.ErrUnknownSendKind},
		{name: "no recipients", params: mail.SendParams{Kind: mail.SendKindNew, From: "ana@stint.dev"}, err: mail.ErrNoRecipients},
		{
			name:   "not an address",
			params: mail.SendParams{Kind: mail.SendKindNew, From: "ana@stint.dev", To: []domain.Address{{Email: "Bo <bo@stint.dev>"}}},
			text:   `"Bo <bo@stint.dev>" is not an email address`,
		},
		{name: "a reply to nothing", params: mail.SendParams{Kind: mail.SendKindReply, From: "ana@stint.dev", To: to}, err: mail.ErrNoAnsweredMessage},
		{name: "a reply to a gone message", params: mail.SendParams{Kind: mail.SendKindReply, MessageID: &missing, From: "ana@stint.dev", To: to}, err: mail.ErrMessageNotFound},
		{name: "an account without SMTP", params: mail.SendParams{Kind: mail.SendKindNew, From: "ana@old.dev", To: to}, err: mail.ErrNoSMTPServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newSendFixture()

			_, err := f.service.Send(t.Context(), tt.params)
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
			} else {
				require.EqualError(t, err, tt.text)
			}

			assert.Empty(t, f.outbox.created)
		})
	}
}

func TestCancelSend(t *testing.T) {
	f := newSendFixture()

	require.NoError(t, f.service.CancelSend(t.Context(), 4))
	assert.Equal(t, []domain.OutboxID{4}, f.outbox.deleted)
	assert.Equal(t, 1, f.sync.outboxPublished)

	f.outbox.deleteErr = domain.ErrOutboxMessageSending
	require.ErrorIs(t, f.service.CancelSend(t.Context(), 4), mail.ErrSendStarted)

	f.outbox.deleteErr = domain.ErrOutboxMessageNotFound
	require.ErrorIs(t, f.service.CancelSend(t.Context(), 4), mail.ErrOutboxMessageNotFound)
	assert.Equal(t, 1, f.sync.outboxPublished)
}

func (f *sendMessages) GetAttachment(_ context.Context, messageID domain.MessageID, part string) (domain.Attachment, error) {
	for _, a := range f.bodies[messageID].Attachments {
		if a.Part == part {
			return a, nil
		}
	}

	return domain.Attachment{}, domain.ErrAttachmentNotFound
}

type sentFile struct {
	name, mimeType string
	data           []byte
}

// attachmentsOf returns the files a sent message carries, after its text.
func attachmentsOf(t *testing.T, raw []byte) []sentFile {
	t.Helper()

	r, err := gomail.CreateReader(bytes.NewReader(raw))
	require.NoError(t, err)

	var files []sentFile
	for {
		part, err := r.NextPart()
		if errors.Is(err, io.EOF) {
			return files
		}
		require.NoError(t, err)

		h, ok := part.Header.(*gomail.AttachmentHeader)
		if !ok {
			continue
		}

		name, err := h.Filename()
		require.NoError(t, err)
		mimeType, _, err := h.ContentType()
		require.NoError(t, err)
		data, err := io.ReadAll(part.Body)
		require.NoError(t, err)
		files = append(files, sentFile{name: name, mimeType: mimeType, data: data})
	}
}

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, data, 0o600))

	return path
}

func TestSendAttachments(t *testing.T) {
	f := newSendFixture()
	pdf := bytes.Repeat([]byte{0x25, 0x50, 0x44, 0x46, 0}, 1000)
	report := writeFile(t, "report.pdf", pdf)
	notes := writeFile(t, "notes", []byte("raw notes"))

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind: mail.SendKindNew,
		From: "ana@stint.dev",
		To:   []domain.Address{{Email: "bo@stint.dev"}},
		Body: "Two files.",
		Attachments: []mail.OutgoingAttachment{
			{Path: report},
			{Path: notes, Name: "Ghi chú.txt"},
		},
	})
	require.NoError(t, err)

	m := parse(t, message.Raw)
	assert.Equal(t, "Two files.", m.body)
	contentType, _, err := m.header.ContentType()
	require.NoError(t, err)
	assert.Equal(t, "multipart/mixed", contentType)
	assert.Equal(t, []sentFile{
		{name: "report.pdf", mimeType: "application/pdf", data: pdf},
		{name: "Ghi chú.txt", mimeType: "text/plain", data: []byte("raw notes")},
	}, attachmentsOf(t, message.Raw))
}

func TestSendRefusesLargeOrMissingAttachments(t *testing.T) {
	f := newSendFixture()
	big := writeFile(t, "big.bin", make([]byte, 15<<20))
	bigger := writeFile(t, "bigger.bin", make([]byte, 11<<20))
	t.Chdir(filepath.Dir(writeFile(t, "notes.txt", []byte("notes"))))

	for _, tt := range []struct {
		name        string
		attachments []mail.OutgoingAttachment
		kind        apperr.Kind
	}{
		{"over 25 MB in all", []mail.OutgoingAttachment{{Path: big}, {Path: bigger}}, apperr.KindInvalid},
		{"missing file", []mail.OutgoingAttachment{{Path: filepath.Join(t.TempDir(), "gone.pdf")}}, apperr.KindInvalid},
		{"a folder", []mail.OutgoingAttachment{{Path: t.TempDir()}}, apperr.KindInvalid},
		{"a relative path", []mail.OutgoingAttachment{{Path: "notes.txt"}}, apperr.KindInvalid},
		{"no source", []mail.OutgoingAttachment{{Name: "x.pdf"}}, apperr.KindInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.service.Send(t.Context(), mail.SendParams{
				Kind:        mail.SendKindNew,
				From:        "ana@stint.dev",
				To:          []domain.Address{{Email: "bo@stint.dev"}},
				Attachments: tt.attachments,
			})
			appErr, ok := errors.AsType[*apperr.Error](err)
			require.True(t, ok, "%v", err)
			assert.Equal(t, tt.kind, appErr.Kind)
		})
	}

	_, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:        mail.SendKindNew,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Email: "bo@stint.dev"}},
		Attachments: []mail.OutgoingAttachment{{Path: big}, {Path: bigger}},
	})
	require.ErrorIs(t, err, mail.ErrAttachmentsTooLarge)
	assert.Empty(t, f.outbox.created)
}

// earlierWithFiles gives the earlier message a file and an inline image, both in the
// attachment cache.
func (f *sendFixture) earlierWithFiles(t *testing.T) domain.MessageID {
	t.Helper()

	id := f.earlier("ana@stint.dev")
	m := f.messages.messages[id]
	m.HasAttachments = true
	f.messages.messages[id] = m

	logo := "logo@stint.dev"
	body := f.messages.bodies[id]
	body.Attachments = []domain.Attachment{
		{MessageID: id, Part: "2", Name: "menu.pdf", MIMEType: "application/pdf", Size: 4},
		{MessageID: id, Part: "3", Name: "logo.png", MIMEType: "image/png", Size: 3, ContentID: &logo, Inline: true},
	}
	f.messages.bodies[id] = body

	f.sync.attachmentDir = t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(f.sync.attachmentDir, "2"), []byte("menu"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(f.sync.attachmentDir, "3"), []byte("png"), 0o600))

	return id
}

func TestSendForwardCarriesTheAttachments(t *testing.T) {
	f := newSendFixture()
	id := f.earlierWithFiles(t)
	extra := writeFile(t, "extra.txt", []byte("more"))

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:        mail.SendKindForward,
		MessageID:   &id,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Email: "dee@stint.dev"}},
		Body:        "See below.",
		Attachments: []mail.OutgoingAttachment{{Path: extra}},
	})
	require.NoError(t, err)

	assert.Equal(t, []sentFile{
		{name: "extra.txt", mimeType: "text/plain", data: []byte("more")},
		{name: "menu.pdf", mimeType: "application/pdf", data: []byte("menu")},
	}, attachmentsOf(t, message.Raw), "the inline image stays behind")
}

func TestSendReplyCarriesNoAttachments(t *testing.T) {
	f := newSendFixture()
	id := f.earlierWithFiles(t)

	message, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:      mail.SendKindReply,
		MessageID: &id,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "bo@stint.dev"}},
		Body:      "Yes.",
	})
	require.NoError(t, err)
	assert.Empty(t, attachmentsOf(t, message.Raw))
}

func TestSendForwardWaitsForAttachmentsNotDownloaded(t *testing.T) {
	f := newSendFixture()
	id := f.earlierWithFiles(t)
	delete(f.messages.bodies, id)

	_, err := f.service.Send(t.Context(), mail.SendParams{
		Kind:      mail.SendKindForward,
		MessageID: &id,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "dee@stint.dev"}},
	})
	require.ErrorIs(t, err, mail.ErrForwardedNotFetched)
}
