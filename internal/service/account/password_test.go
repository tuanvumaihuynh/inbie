package account

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

var savedGmailAccount = domain.Account{
	ID:           7,
	Email:        "ana@gmail.com",
	IMAPHost:     "imap.gmail.com",
	IMAPPort:     993,
	IMAPSecurity: domain.IMAPSecurityTLS,
	SMTPHost:     "smtp.gmail.com",
	SMTPPort:     465,
	SMTPSecurity: domain.SMTPSecurityTLS,
	Username:     "ana@gmail.com",
}

func newPasswordFixture() *fixture {
	f := newFixture()
	f.store.accounts = []domain.Account{savedGmailAccount}
	f.keychain.passwords["7"] = "old-password"

	return f
}

func TestUpdateAccountPassword(t *testing.T) {
	f := newPasswordFixture()

	res, err := f.service.UpdateAccountPassword(t.Context(), UpdateAccountPasswordParams{ID: 7, Password: "new-password"})
	require.NoError(t, err)
	assert.Equal(t, AccountWithStatus{
		Account: savedGmailAccount,
		Status:  domain.AccountStatus{AccountID: 7, State: domain.SyncStateSyncing},
	}, res)
	assert.Equal(t, map[string]string{"7": "new-password"}, f.keychain.passwords)
	assert.Equal(t, []domain.AccountID{7}, f.sync.restarts, "the sync connects again")
	assert.Equal(t, []imap.LoginAndListMailboxesParams{{
		Server:   imap.Server{Host: "imap.gmail.com", Port: 993, Security: domain.IMAPSecurityTLS},
		Username: "ana@gmail.com",
		Password: "new-password",
	}}, f.dialer.got)
	assert.Equal(t, []smtp.LoginParams{{
		Server:   smtp.Server{Host: "smtp.gmail.com", Port: 465, Security: domain.SMTPSecurityTLS},
		Username: "ana@gmail.com",
		Password: "new-password",
	}}, f.smtp.got)
}

func TestUpdateAccountPasswordWithoutSMTPServer(t *testing.T) {
	f := newPasswordFixture()
	f.store.accounts[0].SMTPHost = ""

	_, err := f.service.UpdateAccountPassword(t.Context(), UpdateAccountPasswordParams{ID: 7, Password: "new-password"})
	require.NoError(t, err)
	assert.Empty(t, f.smtp.got)
	assert.Equal(t, map[string]string{"7": "new-password"}, f.keychain.passwords)
}

func TestUpdateAccountPasswordWrongPassword(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture)
	}{
		{name: "imap", setup: func(f *fixture) { f.dialer.err = &imap.LoginError{Text: "Invalid credentials"} }},
		{name: "smtp", setup: func(f *fixture) { f.smtp.err = &smtp.LoginError{Text: "5.7.8 Username and Password not accepted"} }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPasswordFixture()
			tt.setup(f)

			_, err := f.service.UpdateAccountPassword(t.Context(), UpdateAccountPasswordParams{ID: 7, Password: "wrong"})
			assertAppErr(t, err, apperr.KindInvalid, "Google refused the password. Use an App Password, not your Google password.")
			assert.Equal(t, map[string]string{"7": "old-password"}, f.keychain.passwords, "a wrong password is never saved")
			assert.Empty(t, f.sync.restarts)
		})
	}
}

func TestUpdateAccountPasswordRejects(t *testing.T) {
	f := newPasswordFixture()

	_, err := f.service.UpdateAccountPassword(t.Context(), UpdateAccountPasswordParams{ID: 7})
	assertAppErr(t, err, apperr.KindInvalid, "password is required")

	_, err = f.service.UpdateAccountPassword(t.Context(), UpdateAccountPasswordParams{ID: 8, Password: "new-password"})
	require.ErrorIs(t, err, ErrAccountNotFound)
	assert.Empty(t, f.dialer.got)
	assert.Empty(t, f.sync.restarts)
}

func TestUpdateAccountPasswordKeychainFails(t *testing.T) {
	f := newPasswordFixture()
	f.keychain.writeErr = keychain.ErrInteractionNotAllowed

	_, err := f.service.UpdateAccountPassword(t.Context(), UpdateAccountPasswordParams{ID: 7, Password: "new-password"})
	require.ErrorIs(t, err, ErrPasswordNotUpdated)
	require.True(t, errors.Is(err, keychain.ErrInteractionNotAllowed))
	assert.Empty(t, f.sync.restarts)
}
