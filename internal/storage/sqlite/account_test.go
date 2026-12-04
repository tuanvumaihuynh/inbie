package sqlite_test

import (
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestAccountStore(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	got, err := f.accounts.GetAccountByID(ctx, f.account.ID)
	require.NoError(t, err)
	require.Equal(t, f.account, got)

	duplicate := testAccount(f.account.Email)
	require.ErrorIs(t, f.accounts.CreateAccount(ctx, duplicate), domain.ErrAccountExists)

	sameID := f.account
	sameID.Email = "different@stint.dev"
	err = f.accounts.CreateAccount(ctx, sameID)
	require.NotErrorIs(t, err, domain.ErrAccountExists, "a taken id is not a taken email")
	require.ErrorContains(t, err, "create account: ")
	require.ErrorContains(t, err, "UNIQUE constraint failed: accounts.id")

	other := testAccount("alpha@stint.dev")
	require.NoError(t, f.accounts.CreateAccount(ctx, other))

	accounts, err := f.accounts.ListAccounts(ctx)
	require.NoError(t, err)
	require.Equal(t, []domain.Account{other, f.account}, accounts)

	require.NoError(t, f.accounts.DeleteAccount(ctx, other.ID))
	require.ErrorIs(t, f.accounts.DeleteAccount(ctx, other.ID), domain.ErrAccountNotFound)

	_, err = f.accounts.GetAccountByID(ctx, uuid.NewV7())
	require.ErrorIs(t, err, domain.ErrAccountNotFound)
}

func TestDeleteAccountDeletesItsMail(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	id := f.createMessage(t, f.testMessage("license key", testTime(0)))
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: id, Text: "macbook"}))

	require.NoError(t, f.accounts.DeleteAccount(ctx, f.account.ID))

	_, err := f.messages.GetMessageByID(ctx, id)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)
	require.Empty(t, ftsMatches(t, f.db, `"license"`))
	require.Empty(t, ftsMatches(t, f.db, `"macbook"`))
}
