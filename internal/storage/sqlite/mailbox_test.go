package sqlite_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqlc"
)

func TestMailboxStore(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	mailboxes := sqlite.NewMailboxStore(f.db, sqlc.Queries{})

	inbox := domain.MailboxRoleInbox
	mailbox := domain.Mailbox{
		ID:          uuid.NewV7(),
		AccountID:   f.account.ID,
		Path:        "INBOX",
		Role:        &inbox,
		UIDValidity: 7,
		UIDNext:     1,
	}
	require.NoError(t, mailboxes.CreateMailbox(ctx, mailbox))

	duplicate := mailbox
	duplicate.ID = uuid.NewV7()
	require.ErrorIs(t, mailboxes.CreateMailbox(ctx, duplicate), domain.ErrMailboxExists)

	sameID := mailbox
	sameID.Path = "Elsewhere"
	err := mailboxes.CreateMailbox(ctx, sameID)
	require.NotErrorIs(t, err, domain.ErrMailboxExists, "a taken id is not a taken path")
	require.ErrorContains(t, err, "create mailbox: ")
	require.ErrorContains(t, err, "UNIQUE constraint failed: mailboxes.account_id, mailboxes.id")

	orphan := mailbox
	orphan.ID = uuid.NewV7()
	orphan.AccountID = uuid.NewV7()
	require.ErrorIs(t, mailboxes.CreateMailbox(ctx, orphan), domain.ErrAccountNotFound)

	oldest := int64(4200)
	syncedAt := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	mailbox.UIDNext = 4300
	mailbox.HighestModSeq = 99
	mailbox.OldestSyncedUID = &oldest
	mailbox.SyncedAt = &syncedAt
	require.NoError(t, mailboxes.UpdateMailbox(ctx, mailbox))

	got, err := mailboxes.ListMailboxesByAccount(ctx, f.account.ID)
	require.NoError(t, err)
	require.Equal(t, []domain.Mailbox{mailbox}, got)

	id := f.createMessage(t, f.testMessage("license", testTime(0)))
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID, UID: 4299, MessageID: id}))
	require.ErrorIs(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID, UID: 4299, MessageID: id}), domain.ErrLocationExists)

	gotID, err := f.messages.GetMessageIDByLocation(ctx, mailbox.ID, 4299)
	require.NoError(t, err)
	require.Equal(t, id, gotID)

	require.NoError(t, f.messages.DeleteLocation(ctx, mailbox.ID, 4299))
	require.ErrorIs(t, f.messages.DeleteLocation(ctx, mailbox.ID, 4299), domain.ErrLocationNotFound)
	_, err = f.messages.GetMessageIDByLocation(ctx, mailbox.ID, 4299)
	require.ErrorIs(t, err, domain.ErrLocationNotFound)

	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID, UID: 4299, MessageID: id}))
	require.NoError(t, mailboxes.DeleteMailbox(ctx, mailbox.ID))
	require.ErrorIs(t, mailboxes.DeleteMailbox(ctx, mailbox.ID), domain.ErrMailboxNotFound)
	require.ErrorIs(t, mailboxes.UpdateMailbox(ctx, mailbox), domain.ErrMailboxNotFound)

	_, err = f.messages.GetMessageByID(ctx, id)
	require.NoError(t, err, "the message outlives its mailbox")
}
