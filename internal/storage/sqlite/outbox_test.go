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

var outboxBase = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func newOutboxMessage(accountID domain.AccountID, sendAt time.Time, answers *domain.MessageID) domain.OutboxMessage {
	return domain.OutboxMessage{
		AccountID:  accountID,
		From:       "ana@stint.dev",
		To:         []domain.Address{{Kind: domain.AddressKindTo, Name: "Bo", Email: "bo@stint.dev"}, {Kind: domain.AddressKindTo, Email: "cy@stint.dev"}},
		Subject:    "Plans",
		Recipients: []string{"bo@stint.dev", "cy@stint.dev", "dee@stint.dev"},
		Raw:        []byte("Subject: Plans\r\n\r\nHi\r\n"),
		Answers:    answers,
		SendAt:     sendAt,
	}
}

func TestOutboxStore(t *testing.T) {
	f := newFixture(t)
	store := sqlite.NewOutboxStore(f.db, gen.Queries{})
	ctx := t.Context()

	answered := f.createMessage(t, f.testMessage("Lunch", testTime(1)))
	first := newOutboxMessage(f.account.ID, outboxBase.Add(10*time.Second), &answered)
	firstID, err := store.CreateOutboxMessage(ctx, first)
	require.NoError(t, err)
	first.ID = firstID

	second := newOutboxMessage(f.account.ID, outboxBase.Add(5*time.Second), nil)
	second.ID, err = store.CreateOutboxMessage(ctx, second)
	require.NoError(t, err)

	messages, err := store.ListOutboxMessages(ctx)
	require.NoError(t, err)
	assert.Equal(t, []domain.OutboxMessage{second, first}, messages, "the next to leave first")

	next, err := store.GetNextOutboxSendAt(ctx, f.account.ID)
	require.NoError(t, err)
	assert.Equal(t, second.SendAt, next)

	_, err = store.ClaimDueOutboxMessage(ctx, f.account.ID, outboxBase)
	require.ErrorIs(t, err, domain.ErrOutboxMessageNotFound, "nothing is due yet")

	claimed, err := store.ClaimDueOutboxMessage(ctx, f.account.ID, outboxBase.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, second.ID, claimed.ID)
	require.NotNil(t, claimed.SendingAt)
	assert.Equal(t, outboxBase.Add(time.Minute), *claimed.SendingAt)

	require.ErrorIs(t, store.DeleteWaitingOutboxMessage(ctx, second.ID), domain.ErrOutboxMessageSending,
		"a message being sent cannot be taken back")

	next, err = store.GetNextOutboxSendAt(ctx, f.account.ID)
	require.NoError(t, err)
	assert.Equal(t, first.SendAt, next, "a message being sent is not waiting")

	retryAt := outboxBase.Add(2 * time.Minute)
	require.NoError(t, store.UpdateOutboxAfterError(ctx, domain.OutboxFailure{ID: second.ID, Error: "connection reset", RetryAt: retryAt}))
	messages, err = store.ListOutboxMessages(ctx)
	require.NoError(t, err)
	assert.Equal(t, first.ID, messages[0].ID)
	assert.Equal(t, "connection reset", messages[1].Error)
	assert.Nil(t, messages[1].SendingAt)
	assert.Equal(t, retryAt, messages[1].SendAt)

	require.NoError(t, store.UpdateOutboxAfterError(ctx, domain.OutboxFailure{ID: second.ID, Error: "refused", Failed: true, RetryAt: retryAt}))
	_, err = store.ClaimDueOutboxMessage(ctx, f.account.ID, retryAt)
	require.NoError(t, err)
	_, err = store.ClaimDueOutboxMessage(ctx, f.account.ID, retryAt)
	require.ErrorIs(t, err, domain.ErrOutboxMessageNotFound, "a failed message is not sent again")

	require.NoError(t, store.DeleteWaitingOutboxMessage(ctx, second.ID), "a failed message can be removed")
	require.ErrorIs(t, store.DeleteWaitingOutboxMessage(ctx, second.ID), domain.ErrOutboxMessageNotFound)

	require.NoError(t, store.DeleteOutboxMessage(ctx, first.ID))
	_, err = store.GetNextOutboxSendAt(ctx, f.account.ID)
	require.ErrorIs(t, err, domain.ErrOutboxMessageNotFound)
}

func TestOutboxFailsInterruptedSends(t *testing.T) {
	f := newFixture(t)
	store := sqlite.NewOutboxStore(f.db, gen.Queries{})
	ctx := t.Context()

	interrupted, err := store.FailInterruptedSends(ctx)
	require.NoError(t, err)
	assert.False(t, interrupted)

	sending, err := store.CreateOutboxMessage(ctx, newOutboxMessage(f.account.ID, outboxBase, nil))
	require.NoError(t, err)
	waiting, err := store.CreateOutboxMessage(ctx, newOutboxMessage(f.account.ID, outboxBase.Add(time.Hour), nil))
	require.NoError(t, err)
	_, err = store.ClaimDueOutboxMessage(ctx, f.account.ID, outboxBase)
	require.NoError(t, err)

	interrupted, err = store.FailInterruptedSends(ctx)
	require.NoError(t, err)
	assert.True(t, interrupted)

	messages, err := store.ListOutboxMessages(ctx)
	require.NoError(t, err)
	require.Len(t, messages, 2)
	assert.Equal(t, sending, messages[0].ID)
	assert.True(t, messages[0].Failed)
	assert.Nil(t, messages[0].SendingAt)
	assert.Contains(t, messages[0].Error, "may have left")
	assert.Equal(t, waiting, messages[1].ID)
	assert.False(t, messages[1].Failed)
}

func TestOutboxNeverGivesAnIDAgain(t *testing.T) {
	f := newFixture(t)
	store := sqlite.NewOutboxStore(f.db, gen.Queries{})
	ctx := t.Context()

	first, err := store.CreateOutboxMessage(ctx, newOutboxMessage(f.account.ID, outboxBase, nil))
	require.NoError(t, err)
	require.NoError(t, store.DeleteWaitingOutboxMessage(ctx, first))

	// A late Undo Send names the ID of a message that is gone; it must not reach a new one.
	second, err := store.CreateOutboxMessage(ctx, newOutboxMessage(f.account.ID, outboxBase, nil))
	require.NoError(t, err)
	assert.Greater(t, second, first)
	require.ErrorIs(t, store.DeleteWaitingOutboxMessage(ctx, first), domain.ErrOutboxMessageNotFound)
}

func TestOutboxKeepsMessagesOfTheAccount(t *testing.T) {
	f := newFixture(t)
	store := sqlite.NewOutboxStore(f.db, gen.Queries{})
	ctx := t.Context()

	answered := f.createMessage(t, f.testMessage("Lunch", testTime(1)))
	_, err := store.CreateOutboxMessage(ctx, newOutboxMessage(f.account.ID, outboxBase, &answered))
	require.NoError(t, err)

	_, err = store.CreateOutboxMessage(ctx, newOutboxMessage(f.account.ID+100, outboxBase, nil))
	require.ErrorIs(t, err, domain.ErrAccountNotFound)

	require.NoError(t, f.accounts.DeleteAccount(ctx, f.account.ID))
	messages, err := store.ListOutboxMessages(ctx)
	require.NoError(t, err)
	assert.Empty(t, messages, "removing the account removes its outbox")
}
