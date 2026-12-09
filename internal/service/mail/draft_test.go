package mail_test

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
)

type draftFixture struct {
	messages  *sqlite.MessageStore
	mailboxes *sqlite.MailboxStore
	outbox    *sqlite.OutboxStore
	config    *fakeConfig
	sync      *fakeSyncService
	service   *mail.Service

	// ana has a Drafts mailbox, gmail keeps drafts under All Mail, and cy has none.
	ana, gmail, cy domain.Account
	inbox          domain.Mailbox
}

func newDraftFixture(t *testing.T) *draftFixture {
	t.Helper()

	ctx := t.Context()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "inbie.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, sqlite.Migrate(ctx, db))

	accounts := sqlite.NewAccountStore(db, gen.Queries{})
	f := &draftFixture{
		messages:  sqlite.NewMessageStore(db, gen.Queries{}),
		mailboxes: sqlite.NewMailboxStore(db, gen.Queries{}),
		outbox:    sqlite.NewOutboxStore(db, gen.Queries{}),
		config:    &fakeConfig{},
		sync:      &fakeSyncService{attachmentDir: t.TempDir()},
	}

	create := func(email, host string, roles ...domain.MailboxRole) domain.Account {
		a := domain.Account{
			Email: email, IMAPHost: host, IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS, Username: email,
			SMTPHost: "smtp.stint.dev", SMTPPort: 465, SMTPSecurity: domain.SMTPSecurityTLS, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		}
		a.ID, err = accounts.CreateAccount(ctx, a)
		require.NoError(t, err)

		for _, r := range roles {
			mb := domain.Mailbox{AccountID: a.ID, Path: string(r), Role: new(r), UIDValidity: 1, UIDNext: 10}
			mb.ID, err = f.mailboxes.CreateMailbox(ctx, mb)
			require.NoError(t, err)

			if r == domain.MailboxRoleInbox {
				f.inbox = mb
			}
		}

		return a
	}
	f.ana = create("ana@stint.dev", "imap.stint.dev", domain.MailboxRoleInbox, domain.MailboxRoleDrafts, domain.MailboxRoleTrash)
	f.gmail = create("ana@gmail.com", domain.GmailIMAPHost, domain.MailboxRoleAll, domain.MailboxRoleTrash)
	f.cy = create("cy@stint.dev", "imap.stint.dev")

	f.service = mail.New(discardLogger(), sqlite.NewSearchStore(db), f.messages, f.mailboxes, accounts, f.outbox, nil, f.config, f.sync)

	return f
}

// draftsView returns the IDs of the messages the Drafts view lists.
func (f *draftFixture) draftsView(t *testing.T) []domain.MessageID {
	t.Helper()

	res, err := f.service.ListThreads(t.Context(), mail.ListThreadsParams{View: mail.View{Role: role(domain.MailboxRoleDrafts)}})
	require.NoError(t, err)

	ids := make([]domain.MessageID, len(res.Threads))
	for i, thread := range res.Threads {
		ids[i] = thread.MessageID
	}

	return ids
}

// receive stores a message in ana's inbox, with a body and the Message-ID header.
func (f *draftFixture) receive(t *testing.T, header string) domain.Message {
	t.Helper()

	threads, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{{
		UID: 1,
		Message: domain.Message{
			MessageIDHeader: &header,
			Subject:         "Lunch",
			Addresses:       []domain.Address{{Kind: domain.AddressKindFrom, Email: "bo@stint.dev"}},
			ReceivedAt:      time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC),
		},
	}})
	require.NoError(t, err)
	require.Len(t, threads, 1)

	id, err := f.messages.GetMessageIDByLocation(t.Context(), f.inbox.ID, 1)
	require.NoError(t, err)
	m, err := f.messages.GetMessageByID(t.Context(), id)
	require.NoError(t, err)

	return m
}

func (f *draftFixture) uploads(t *testing.T, accountID domain.AccountID) []domain.DraftUpload {
	t.Helper()

	uploads, err := f.messages.ListDraftUploads(t.Context(), accountID, time.Now().Add(time.Hour))
	require.NoError(t, err)

	return uploads
}

func TestSaveDraftListsAndReplacesIt(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	plan := writeFile(t, "plan.pdf", []byte("%PDF plan"))

	first, err := f.service.SaveDraft(ctx, mail.SaveDraftParams{
		Kind:        mail.SendKindNew,
		From:        "Ana@stint.dev",
		To:          []domain.Address{{Name: "Bo", Email: "bo@stint.dev"}},
		Bcc:         []domain.Address{{Email: "dee@stint.dev"}},
		Subject:     " Plan ",
		Body:        "First words",
		Attachments: []mail.OutgoingAttachment{{Path: plan}},
	})
	require.NoError(t, err)
	id := first.Draft.ID
	assert.Equal(t, f.ana.ID, first.Draft.AccountID)
	assert.Equal(t, domain.DraftKindNew, first.Draft.Kind)
	assert.Equal(t, "Plan", first.Subject)
	assert.Equal(t, []domain.MessageID{id}, f.draftsView(t), "the Drafts view lists it at once")

	second, err := f.service.SaveDraft(ctx, mail.SaveDraftParams{
		DraftID:     &id,
		Kind:        mail.SendKindNew,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Name: "Bo", Email: "bo@stint.dev"}},
		Cc:          []domain.Address{{Email: "cy@stint.dev"}},
		Bcc:         []domain.Address{{Email: "dee@stint.dev"}},
		Subject:     "Plan",
		Body:        "Second words",
		Attachments: []mail.OutgoingAttachment{{MessageID: &id, Part: "2"}},
	})
	require.NoError(t, err)
	assert.Equal(t, id, second.Draft.ID, "a save keeps the draft's ID")
	assert.Equal(t, []domain.MessageID{id}, f.draftsView(t), "one draft, not two")

	got, err := f.service.GetDraft(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "ana@stint.dev", got.From)
	assert.Equal(t, []domain.Address{{Kind: domain.AddressKindTo, Name: "Bo", Email: "bo@stint.dev"}}, got.To)
	assert.Equal(t, []domain.Address{{Kind: domain.AddressKindCc, Email: "cy@stint.dev"}}, got.Cc)
	assert.Equal(t, []domain.Address{{Kind: domain.AddressKindBcc, Email: "dee@stint.dev"}}, got.Bcc)
	assert.Equal(t, "Plan", got.Subject)
	assert.Equal(t, "Second words", got.Body)
	require.Len(t, got.Attachments, 1)
	assert.Equal(t, "plan.pdf", got.Attachments[0].Name)
	assert.Equal(t, "application/pdf", got.Attachments[0].MIMEType)
	assert.Equal(t, "2", got.Attachments[0].Part)

	uploads := f.uploads(t, f.ana.ID)
	require.Len(t, uploads, 1, "the version that never left gives way to the new one")
	assert.Equal(t, id, uploads[0].MessageID)
	assert.Equal(t, int64(2), uploads[0].Version)
	assert.Contains(t, string(uploads[0].Raw), "Second words")
	assert.Contains(t, string(uploads[0].Raw), "Bcc: <dee@stint.dev>", "a draft keeps its Bcc")
	assert.Contains(t, string(uploads[0].Raw), "plan.pdf")

	assert.Equal(t, []domain.AccountID{f.ana.ID, f.ana.ID}, f.sync.draftsSaved)
	require.Len(t, f.sync.putFiles, 2)
	assert.Equal(t, map[string][]byte{"2": []byte("%PDF plan")}, f.sync.putFiles[1].Files)
}

func TestSaveDraftOnGmail(t *testing.T) {
	f := newDraftFixture(t)

	draft, err := f.service.SaveDraft(t.Context(), mail.SaveDraftParams{Kind: mail.SendKindNew, From: "ana@gmail.com", Body: "Hi"})
	require.NoError(t, err)

	m, err := f.messages.GetMessageByID(t.Context(), draft.Draft.ID)
	require.NoError(t, err)
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleDrafts}, m.LabelRoles)
	assert.Equal(t, []domain.MessageID{draft.Draft.ID}, f.draftsView(t))
}

func TestSaveDraftReplyKeepsTheThread(t *testing.T) {
	f := newDraftFixture(t)
	earlier := f.receive(t, "lunch-1@stint.dev")

	draft, err := f.service.SaveDraft(t.Context(), mail.SaveDraftParams{
		Kind:      mail.SendKindReply,
		MessageID: &earlier.ID,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "bo@stint.dev"}},
		Body:      "Yes",
	})
	require.NoError(t, err)

	got, err := f.service.GetDraft(t.Context(), draft.Draft.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.DraftKindReply, got.Draft.Kind)
	assert.Equal(t, &earlier.ID, got.Draft.Answers)
	assert.Equal(t, "Yes", got.Body, "a reply draft quotes nothing")

	m, err := f.messages.GetMessageByID(t.Context(), draft.Draft.ID)
	require.NoError(t, err)
	assert.Equal(t, earlier.ThreadID, m.ThreadID)
}

func TestSaveDraftFromASpaceAddress(t *testing.T) {
	f := newDraftFixture(t)
	f.config.cfg = config.Config{Spaces: map[string]config.Space{
		"work": {ID: "work", Color: "blue", Aliases: []string{"hello@stint.dev"}},
	}}
	earlier := f.receive(t, "lunch-1@stint.dev")

	draft, err := f.service.SaveDraft(t.Context(), mail.SaveDraftParams{
		Kind:      mail.SendKindReply,
		MessageID: &earlier.ID,
		From:      "hello@stint.dev",
		Body:      "Yes",
	})
	require.NoError(t, err)
	assert.Equal(t, f.ana.ID, draft.Draft.AccountID, "the draft goes to the account of the earlier message")

	got, err := f.service.GetDraft(t.Context(), draft.Draft.ID)
	require.NoError(t, err)
	assert.Equal(t, "hello@stint.dev", got.From)

	uploads := f.uploads(t, f.ana.ID)
	require.Len(t, uploads, 1)
	assert.Contains(t, string(uploads[0].Raw), "From: <hello@stint.dev>")
}

func TestSaveDraftInAnotherAccount(t *testing.T) {
	f := newDraftFixture(t)

	first, err := f.service.SaveDraft(t.Context(), mail.SaveDraftParams{Kind: mail.SendKindNew, From: "ana@stint.dev", Body: "Hi"})
	require.NoError(t, err)

	moved, err := f.service.SaveDraft(t.Context(), mail.SaveDraftParams{DraftID: &first.Draft.ID, Kind: mail.SendKindNew, From: "ana@gmail.com", Body: "Hi"})
	require.NoError(t, err)
	assert.NotEqual(t, first.Draft.ID, moved.Draft.ID)
	assert.Equal(t, f.gmail.ID, moved.Draft.AccountID)

	_, err = f.service.GetDraft(t.Context(), first.Draft.ID)
	require.ErrorIs(t, err, mail.ErrDraftNotFound)
	assert.Equal(t, []domain.MessageID{moved.Draft.ID}, f.draftsView(t))
}

func TestDraftErrors(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	earlier := f.receive(t, "lunch-1@stint.dev")

	_, err := f.service.SaveDraft(ctx, mail.SaveDraftParams{Kind: mail.SendKindNew, From: "cy@stint.dev"})
	require.ErrorIs(t, err, mail.ErrNoDraftsMailbox)

	_, err = f.service.SaveDraft(ctx, mail.SaveDraftParams{Kind: mail.SendKindNew, From: "someone@stint.dev"})
	require.ErrorIs(t, err, mail.ErrSendFromAlias)

	_, err = f.service.SaveDraft(ctx, mail.SaveDraftParams{Kind: mail.SendKindReply, MessageID: &earlier.ID, From: "ana@gmail.com"})
	require.ErrorIs(t, err, mail.ErrSendFromOtherAccount)

	_, err = f.service.SaveDraft(ctx, mail.SaveDraftParams{From: "ana@stint.dev"})
	require.ErrorIs(t, err, mail.ErrUnknownSendKind)

	_, err = f.service.SaveDraft(ctx, mail.SaveDraftParams{Kind: mail.SendKindReply, From: "ana@stint.dev"})
	require.ErrorIs(t, err, mail.ErrNoAnsweredMessage)

	_, err = f.service.SaveDraft(ctx, mail.SaveDraftParams{DraftID: &earlier.ID, Kind: mail.SendKindNew, From: "ana@stint.dev"})
	require.ErrorIs(t, err, mail.ErrDraftNotFound, "received mail is no draft")

	_, err = f.service.GetDraft(ctx, earlier.ID)
	require.ErrorIs(t, err, mail.ErrDraftNotFound)

	require.ErrorIs(t, f.service.DeleteDraft(ctx, earlier.ID), mail.ErrDraftNotFound)
}

func TestDraftFromAnotherApp(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	mailboxes, err := f.mailboxes.ListMailboxesByAccount(ctx, f.ana.ID)
	require.NoError(t, err)

	var drafts domain.Mailbox
	for _, mb := range mailboxes {
		if mb.Role != nil && *mb.Role == domain.MailboxRoleDrafts {
			drafts = mb
		}
	}

	header := "other-app@stint.dev"
	_, err = f.messages.SaveMailboxMessages(ctx, drafts, []domain.LocatedMessage{{
		UID: 4,
		Message: domain.Message{
			MessageIDHeader: &header,
			Subject:         "Notes",
			Addresses: []domain.Address{
				{Kind: domain.AddressKindFrom, Email: "ana@stint.dev"},
				{Kind: domain.AddressKindTo, Email: "bo@stint.dev"},
				{Kind: domain.AddressKindBcc, Email: "dee@stint.dev"},
			},
			ReceivedAt: time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC),
		},
	}})
	require.NoError(t, err)
	id, err := f.messages.GetMessageIDByLocation(ctx, drafts.ID, 4)
	require.NoError(t, err)
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: id, Text: "Mine\n", Quoted: "> theirs"}))

	got, err := f.service.GetDraft(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, domain.DraftKindNew, got.Draft.Kind)
	assert.Equal(t, "Mine\n\n> theirs", got.Body, "the text keeps what it quotes")
	assert.Equal(t, "Notes", got.Subject)
	assert.Equal(t, []domain.Address{{Kind: domain.AddressKindBcc, Email: "dee@stint.dev"}}, got.Bcc)

	require.NoError(t, f.service.DeleteDraft(ctx, id))
	assert.Empty(t, f.draftsView(t))
	assert.Equal(t, []domain.MessageID{id}, f.sync.discarded)
	assert.Equal(t, []domain.AccountID{f.ana.ID}, f.sync.queued)

	removals, err := f.messages.ListDraftRemovals(ctx, f.ana.ID)
	require.NoError(t, err)
	require.Len(t, removals, 1)
	assert.Equal(t, header, removals[0].MessageIDHeader, "the server copy goes too")
}

func TestSendFromDraftDeletesIt(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	plan := writeFile(t, "plan.pdf", []byte("%PDF plan"))

	draft, err := f.service.SaveDraft(ctx, mail.SaveDraftParams{
		Kind:        mail.SendKindNew,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Email: "bo@stint.dev"}},
		Body:        "Hi",
		Attachments: []mail.OutgoingAttachment{{Path: plan}},
	})
	require.NoError(t, err)
	id := draft.Draft.ID

	message, err := f.service.Send(ctx, mail.SendParams{
		Kind:        mail.SendKindNew,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Email: "bo@stint.dev"}},
		Body:        "Hi",
		Attachments: []mail.OutgoingAttachment{{MessageID: &id, Part: "2"}},
		DraftID:     &id,
	})
	require.NoError(t, err)
	assert.Equal(t, []sentFile{{name: "plan.pdf", mimeType: "application/pdf", data: []byte("%PDF plan")}}, attachmentsOf(t, message.Raw))

	_, err = f.service.GetDraft(ctx, id)
	require.ErrorIs(t, err, mail.ErrDraftNotFound)
	assert.Empty(t, f.draftsView(t))
	assert.Empty(t, f.uploads(t, f.ana.ID), "the version that never left stays here")
}

func TestDeleteThreadKeepsADraftTheServerHasNot(t *testing.T) {
	f := newDraftFixture(t)
	earlier := f.receive(t, "lunch-1@stint.dev")

	draft, err := f.service.SaveDraft(t.Context(), mail.SaveDraftParams{
		Kind:      mail.SendKindReply,
		MessageID: &earlier.ID,
		From:      "ana@stint.dev",
		Body:      "Yes",
	})
	require.NoError(t, err)

	_, err = f.service.Delete(t.Context(), []domain.ThreadID{earlier.ThreadID})
	require.NoError(t, err)
	assert.Equal(t, []domain.MessageID{draft.Draft.ID}, f.draftsView(t), "the draft waits for the server")
}

func TestDeleteDraftWhileSavingLeavesNoFiles(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	plan := writeFile(t, "plan.pdf", []byte("%PDF plan"))

	deleted := make(chan error, 1)
	f.sync.beforePut = func(params inbiesync.PutAttachmentsParams) {
		f.sync.beforePut = nil
		go func() { deleted <- f.service.DeleteDraft(ctx, params.MessageID) }()
		time.Sleep(50 * time.Millisecond)
	}

	saved, err := f.service.SaveDraft(ctx, mail.SaveDraftParams{
		Kind:        mail.SendKindNew,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Email: "bo@stint.dev"}},
		Subject:     "Plan",
		Attachments: []mail.OutgoingAttachment{{Path: plan}},
	})
	require.NoError(t, err)
	require.NoError(t, <-deleted)

	id := saved.Draft.ID
	assert.Equal(t, []string{fmt.Sprintf("put %d", id), fmt.Sprintf("delete %d", id)}, f.sync.cacheEvents, "the delete takes the files the save wrote")
}
