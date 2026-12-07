package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

type draftFixture struct {
	fixture
	drafts domain.Mailbox
}

func newDraftFixture(t *testing.T) draftFixture {
	t.Helper()

	f := draftFixture{fixture: newFixture(t)}
	f.drafts = createMailbox(t, sqlite.NewMailboxStore(f.db, gen.Queries{}), domain.Mailbox{
		AccountID: f.account.ID, Path: "Drafts", Role: new(domain.MailboxRoleDrafts), UIDValidity: 1, UIDNext: 1,
	})

	return f
}

// version is a version of a draft saved at at, replacing id when it is not nil.
func (f draftFixture) version(id *domain.MessageID, header string, at time.Time) domain.DraftVersion {
	return domain.DraftVersion{
		ID:   id,
		Kind: domain.DraftKindNew,
		Message: domain.Message{
			AccountID:       f.account.ID,
			MessageIDHeader: &header,
			Subject:         "Plan " + header,
			Addresses:       []domain.Address{{Kind: domain.AddressKindFrom, Email: "me@stint.dev"}, {Kind: domain.AddressKindBcc, Email: "dee@stint.dev"}},
			SentAt:          &at,
			ReceivedAt:      at,
			Flags:           domain.MessageFlags{Seen: true},
		},
		Body:      domain.MessageBody{Text: "text of " + header},
		MailboxID: f.drafts.ID,
		Raw:       []byte("raw " + header),
		SavedAt:   at,
	}
}

func (f draftFixture) save(t *testing.T, version domain.DraftVersion) domain.MessageID {
	t.Helper()

	saved, err := f.messages.SaveDraft(t.Context(), version)
	require.NoError(t, err)

	return saved.Draft.ID
}

func (f draftFixture) uploads(t *testing.T) []domain.DraftUpload {
	t.Helper()

	uploads, err := f.messages.ListDraftUploads(t.Context(), f.account.ID, testTime(1000))
	require.NoError(t, err)

	return uploads
}

func (f draftFixture) removals(t *testing.T) []string {
	t.Helper()

	removals, err := f.messages.ListDraftRemovals(t.Context(), f.account.ID)
	require.NoError(t, err)

	headers := make([]string, len(removals))
	for i, r := range removals {
		headers[i] = r.MessageIDHeader
	}

	return headers
}

func (f draftFixture) upload(t *testing.T, upload domain.DraftUpload, uid int64) []domain.ThreadID {
	t.Helper()

	threads, err := f.messages.CompleteDraftUpload(t.Context(), domain.DraftUploaded{
		Upload:    upload,
		MailboxID: f.drafts.ID,
		Location:  &domain.Location{MailboxID: f.drafts.ID, UID: uid, MessageID: upload.MessageID},
	})
	require.NoError(t, err)

	return threads
}

func TestSaveDraftReplacesAWaitingVersion(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()

	id := f.save(t, f.version(nil, "v1@stint.dev", testTime(1)))
	placeholders := f.placeholders(t, id)
	require.Len(t, placeholders, 1, "the Drafts mailbox lists it before the server has it")
	assert.Equal(t, f.drafts.ID, placeholders[0].MailboxID)
	assert.LessOrEqual(t, placeholders[0].UID, domain.DraftPlaceholderMax)

	require.Equal(t, id, f.save(t, f.version(&id, "v2@stint.dev", testTime(2))))
	assert.Empty(t, f.removals(t), "the server never had the first version")

	uploads := f.uploads(t)
	require.Len(t, uploads, 1)
	assert.Equal(t, domain.DraftUpload{MessageID: id, AccountID: f.account.ID, Version: 2, Raw: []byte("raw v2@stint.dev"), MessageIDHeader: "v2@stint.dev"}, uploads[0])

	early, err := f.messages.ListDraftUploads(ctx, f.account.ID, testTime(1))
	require.NoError(t, err)
	assert.Empty(t, early, "a draft saved since waits")

	m, err := f.messages.GetMessageByID(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "Plan v2@stint.dev", m.Subject)
	assert.ElementsMatch(t, []domain.Address{{Kind: domain.AddressKindFrom, Email: "me@stint.dev"}, {Kind: domain.AddressKindBcc, Email: "dee@stint.dev"}}, m.Addresses)

	body, err := f.messages.GetMessageBody(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "text of v2@stint.dev", body.Text)

	draft, err := f.messages.GetDraft(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, domain.Draft{ID: id, AccountID: f.account.ID, Kind: domain.DraftKindNew}, draft)
}

func TestCompleteDraftUpload(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()

	id := f.save(t, f.version(nil, "v1@stint.dev", testTime(1)))
	gmailID := int64(777)
	threads, err := f.messages.CompleteDraftUpload(ctx, domain.DraftUploaded{
		Upload:         f.uploads(t)[0],
		MailboxID:      f.drafts.ID,
		Location:       &domain.Location{MailboxID: f.drafts.ID, UID: 5, MessageID: id},
		GmailMessageID: &gmailID,
	})
	require.NoError(t, err)
	require.Len(t, threads, 1)
	assert.Empty(t, f.uploads(t))

	got, err := f.messages.GetMessageIDByLocation(ctx, f.drafts.ID, 5)
	require.NoError(t, err)
	assert.Equal(t, id, got)
	assert.Empty(t, f.placeholders(t, id))

	m, err := f.messages.GetMessageByID(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, &gmailID, m.GmailMessageID)

	// A version saved over the one on the server queues that one's removal.
	require.Equal(t, id, f.save(t, f.version(&id, "v2@stint.dev", testTime(2))))
	assert.Equal(t, []string{"v1@stint.dev"}, f.removals(t))
	require.Len(t, f.uploads(t), 1)
}

func TestCompleteDraftUploadOfAnOldVersion(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()

	id := f.save(t, f.version(nil, "v1@stint.dev", testTime(1)))
	first := f.uploads(t)[0]
	f.save(t, f.version(&id, "v2@stint.dev", testTime(2)))

	assert.Empty(t, f.upload(t, first, 5))
	assert.Equal(t, []string{"v1@stint.dev"}, f.removals(t), "the copy that went up late goes again")

	uploads := f.uploads(t)
	require.Len(t, uploads, 1)
	assert.Equal(t, "v2@stint.dev", uploads[0].MessageIDHeader)

	assert.Len(t, f.placeholders(t, id), 1, "the latest version still waits")

	removals, err := f.messages.ListDraftRemovals(ctx, f.account.ID)
	require.NoError(t, err)
	require.NoError(t, f.messages.DeleteDraftRemoval(ctx, removals[0].ID))
	assert.Empty(t, f.removals(t))
}

func TestDeleteDraft(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()

	waiting := f.save(t, f.version(nil, "waiting@stint.dev", testTime(1)))
	uploaded := f.save(t, f.version(nil, "uploaded@stint.dev", testTime(2)))
	for _, u := range f.uploads(t) {
		if u.MessageID == uploaded {
			f.upload(t, u, 9)
		}
	}

	m, err := f.messages.GetMessageByID(ctx, uploaded)
	require.NoError(t, err)

	change, err := f.messages.DeleteDraft(ctx, uploaded)
	require.NoError(t, err)
	assert.Equal(t, domain.LocalChange{Threads: []domain.ThreadID{m.ThreadID}, Accounts: []domain.AccountID{f.account.ID}}, change)
	assert.Equal(t, []string{"uploaded@stint.dev"}, f.removals(t))

	_, err = f.messages.GetMessageByID(ctx, uploaded)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)
	_, err = f.messages.GetThreadByID(ctx, m.ThreadID)
	require.ErrorIs(t, err, domain.ErrThreadNotFound, "the empty thread goes too")

	_, err = f.messages.DeleteDraft(ctx, waiting)
	require.NoError(t, err)
	assert.Equal(t, []string{"uploaded@stint.dev"}, f.removals(t), "a draft the server never had needs no removal")
	assert.Empty(t, f.uploads(t))

	_, err = f.messages.DeleteDraft(ctx, waiting)
	require.ErrorIs(t, err, domain.ErrDraftNotFound)

	received := f.createMessage(t, f.testMessage("hello", testTime(3)))
	_, err = f.messages.DeleteDraft(ctx, received)
	require.ErrorIs(t, err, domain.ErrDraftNotFound, "only drafts")
	_, err = f.messages.GetDraft(ctx, received)
	require.ErrorIs(t, err, domain.ErrDraftNotFound)
	_, err = f.messages.SaveDraft(ctx, f.version(&received, "x@stint.dev", testTime(4)))
	require.ErrorIs(t, err, domain.ErrDraftNotFound)
}

func TestCompleteDraftUploadOfADeletedDraft(t *testing.T) {
	f := newDraftFixture(t)

	id := f.save(t, f.version(nil, "gone@stint.dev", testTime(1)))
	upload := f.uploads(t)[0]
	_, err := f.messages.DeleteDraft(t.Context(), id)
	require.NoError(t, err)

	f.upload(t, upload, 3)
	assert.Equal(t, []string{"gone@stint.dev"}, f.removals(t))
}

// placeholders returns the locations of the message with id that wait for the server.
func (f draftFixture) placeholders(t *testing.T, id domain.MessageID) []domain.Location {
	t.Helper()

	locations, err := f.messages.ListMessageLocations(t.Context(), id)
	require.NoError(t, err)

	var placeholders []domain.Location
	for _, l := range locations {
		if l.UID < 0 {
			placeholders = append(placeholders, l)
		}
	}

	return placeholders
}

func TestUnsentDraftSurvivesMailboxReset(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	mailboxes := sqlite.NewMailboxStore(f.db, gen.Queries{})

	id := f.save(t, f.version(nil, "v1@stint.dev", testTime(1)))
	reset := f.drafts
	reset.UIDValidity = 2
	require.NoError(t, mailboxes.ResetMailbox(ctx, reset))

	deleted, err := f.messages.DeleteMessagesWithoutLocation(ctx, f.account.ID)
	require.NoError(t, err)
	assert.Empty(t, deleted.Messages)
	assert.Len(t, f.placeholders(t, id), 1, "the Drafts mailbox still lists it")
	require.Len(t, f.uploads(t), 1, "it still waits for the server")
}

func TestUnsentDraftSurvivesMailboxDeletion(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	mailboxes := sqlite.NewMailboxStore(f.db, gen.Queries{})

	id := f.save(t, f.version(nil, "v1@stint.dev", testTime(1)))
	upload := f.uploads(t)[0]
	require.NoError(t, mailboxes.DeleteMailbox(ctx, f.drafts.ID))

	deleted, err := f.messages.DeleteMessagesWithoutLocation(ctx, f.account.ID)
	require.NoError(t, err)
	assert.Empty(t, deleted.Messages)
	_, err = f.messages.GetDraft(ctx, id)
	require.NoError(t, err)

	renamed := createMailbox(t, mailboxes, domain.Mailbox{
		AccountID: f.account.ID, Path: "Saved", Role: new(domain.MailboxRoleDrafts), UIDValidity: 1, UIDNext: 1,
	})
	_, err = f.messages.CompleteDraftUpload(ctx, domain.DraftUploaded{Upload: upload, MailboxID: renamed.ID})
	require.NoError(t, err)

	placeholders := f.placeholders(t, id)
	require.Len(t, placeholders, 1, "the new Drafts mailbox lists it until the server copy is found")
	assert.Equal(t, renamed.ID, placeholders[0].MailboxID)
}

func TestDraftNotFoundAfterUploadKeepsItsID(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()

	answered := f.createMessage(t, f.testMessage("Invoice", testTime(0)))
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: f.drafts.ID, UID: 1, MessageID: answered}))
	version := f.version(nil, "v1@stint.dev", testTime(1))
	version.Kind, version.Answers = domain.DraftKindForward, &answered
	id := f.save(t, version)

	_, err := f.messages.CompleteDraftUpload(ctx, domain.DraftUploaded{Upload: f.uploads(t)[0], MailboxID: f.drafts.ID})
	require.NoError(t, err)
	assert.Empty(t, f.uploads(t), "the server took it")
	require.Len(t, f.placeholders(t, id), 1, "it stays listed until the mailbox sync finds it")

	deleted, err := f.messages.DeleteMessagesWithoutLocation(ctx, f.account.ID)
	require.NoError(t, err)
	assert.Empty(t, deleted.Messages)

	header := "v1@stint.dev"
	gmailID := int64(4242)
	_, err = f.messages.SaveMailboxMessages(ctx, f.drafts, []domain.LocatedMessage{{
		UID: 7,
		Message: domain.Message{
			MessageIDHeader: &header,
			GmailMessageID:  &gmailID,
			Subject:         "Plan v1@stint.dev",
			ReceivedAt:      testTime(2),
			Flags:           domain.MessageFlags{Seen: true},
		},
	}})
	require.NoError(t, err)

	got, err := f.messages.GetMessageIDByLocation(ctx, f.drafts.ID, 7)
	require.NoError(t, err)
	assert.Equal(t, id, got, "the server copy takes the draft's place")
	assert.Empty(t, f.placeholders(t, id))

	m, err := f.messages.GetMessageByID(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, &gmailID, m.GmailMessageID)

	draft, err := f.messages.GetDraft(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, domain.Draft{ID: id, AccountID: f.account.ID, Kind: domain.DraftKindForward, Answers: &answered}, draft)

	require.Equal(t, id, f.save(t, f.version(&id, "v2@stint.dev", testTime(3))), "the draft can be saved again")
	assert.Equal(t, []string{"v1@stint.dev"}, f.removals(t))
}

func TestDraftAndMovePlaceholdersNeverMeet(t *testing.T) {
	f := newDraftFixture(t)
	ctx := t.Context()
	mailboxes := sqlite.NewMailboxStore(f.db, gen.Queries{})
	inbox := createMailbox(t, mailboxes, domain.Mailbox{
		AccountID: f.account.ID, Path: "INBOX", Role: new(domain.MailboxRoleInbox), UIDValidity: 1, UIDNext: 1,
	})

	epoch := time.Unix(0, 0).UTC()
	received := f.createMessage(t, f.testMessage("Invoice", epoch))
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: inbox.ID, UID: 1, MessageID: received}))
	id := f.save(t, f.version(nil, "v1@stint.dev", epoch))
	require.Equal(t, domain.MessageID(1), id, "the draft's ID is the move's change ID")

	_, err := f.messages.MoveThreads(ctx, []domain.ThreadID{f.thread.ID}, f.drafts.ID)
	require.NoError(t, err)

	changes, err := f.messages.ListPendingChanges(ctx, f.account.ID)
	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.Equal(t, int64(1), changes[0].ID)

	locations, err := f.messages.ListMessageLocations(ctx, received)
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{{MailboxID: f.drafts.ID, UID: changes[0].PlaceholderUID(), MessageID: received}}, locations)
	require.Len(t, f.placeholders(t, id), 1)
	assert.NotEqual(t, changes[0].PlaceholderUID(), f.placeholders(t, id)[0].UID)
}
