package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestAccountStore(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	got, err := f.accounts.GetAccountByID(ctx, f.account.ID)
	require.NoError(t, err)
	require.Equal(t, f.account, got)

	_, err = f.accounts.CreateAccount(ctx, testAccount(f.account.Email))
	require.ErrorIs(t, err, domain.ErrAccountExists)

	other := testAccount("alpha@stint.dev")
	other.ID = f.account.ID
	other.ID, err = f.accounts.CreateAccount(ctx, other)
	require.NoError(t, err)
	require.NotEqual(t, f.account.ID, other.ID, "the database picks the id")

	accounts, err := f.accounts.ListAccounts(ctx)
	require.NoError(t, err)
	require.Equal(t, []domain.Account{other, f.account}, accounts)

	require.NoError(t, f.accounts.DeleteAccount(ctx, other.ID))
	require.ErrorIs(t, f.accounts.DeleteAccount(ctx, other.ID), domain.ErrAccountNotFound)

	_, err = f.accounts.GetAccountByID(ctx, other.ID)
	require.ErrorIs(t, err, domain.ErrAccountNotFound)
}

func TestDeletedAccountIDIsNotReused(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	last, err := f.accounts.CreateAccount(ctx, testAccount("last@stint.dev"))
	require.NoError(t, err)
	require.NoError(t, f.accounts.DeleteAccount(ctx, last))

	next, err := f.accounts.CreateAccount(ctx, testAccount("next@stint.dev"))
	require.NoError(t, err)
	require.Greater(t, next, last, "the highest id stays taken after its account is deleted")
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

func TestUpdateAccountSignature(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	require.NoError(t, f.accounts.UpdateAccountSignature(ctx, f.account.ID, "Ana\nstint.dev"))

	accounts, err := f.accounts.ListAccounts(ctx)
	require.NoError(t, err)
	require.Len(t, accounts, 1)
	require.Equal(t, "Ana\nstint.dev", accounts[0].Signature)

	got, err := f.accounts.GetAccountByID(ctx, f.account.ID)
	require.NoError(t, err)
	require.Equal(t, "Ana\nstint.dev", got.Signature)

	require.ErrorIs(t, f.accounts.UpdateAccountSignature(ctx, f.account.ID+1, "x"), domain.ErrAccountNotFound)
}
