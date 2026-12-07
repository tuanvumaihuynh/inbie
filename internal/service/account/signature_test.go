package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestUpdateAccountSignature(t *testing.T) {
	f := newFixture()
	f.store.accounts = []domain.Account{{ID: 1, Email: "ana@gmail.com"}}

	res, err := f.service.UpdateAccountSignature(t.Context(), UpdateAccountSignatureParams{ID: 1, Signature: "Ana\nstint.dev"})
	require.NoError(t, err)
	assert.Equal(t, AccountWithStatus{
		Account: domain.Account{ID: 1, Email: "ana@gmail.com", Signature: "Ana\nstint.dev"},
		Status:  domain.AccountStatus{AccountID: 1, State: domain.SyncStateSyncing},
	}, res)

	accounts, err := f.service.ListAccounts(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "Ana\nstint.dev", accounts[0].Account.Signature)

	_, err = f.service.UpdateAccountSignature(t.Context(), UpdateAccountSignatureParams{ID: 2, Signature: "x"})
	require.ErrorIs(t, err, ErrAccountNotFound)
}
