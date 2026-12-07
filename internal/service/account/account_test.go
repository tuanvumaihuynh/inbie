package account

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/autoconfig"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

func TestAddGmailAccount(t *testing.T) {
	f := newFixture()

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{
		Email:    " ana@gmail.com ",
		Password: "app-password",
	})
	require.NoError(t, err)

	want := domain.Account{
		ID:           1,
		Email:        "ana@gmail.com",
		IMAPHost:     "imap.gmail.com",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     "smtp.gmail.com",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Username:     "ana@gmail.com",
		CreatedAt:    f.now,
	}
	assert.Equal(t, want, account)
	assert.Equal(t, []domain.Account{want}, f.store.accounts)
	assert.Equal(t, map[string]string{"1": "app-password"}, f.keychain.passwords)
	assert.Equal(t, 1, f.sync.changes, "sync starts on the new account")
	assert.Equal(t, []string{"ana@gmail.com"}, f.finder.got, "the servers are found from the email")
	assert.Equal(t, []imap.LoginAndListMailboxesParams{{
		Server:   imap.Server{Host: "imap.gmail.com", Port: 993, Security: domain.IMAPSecurityTLS},
		Username: "ana@gmail.com",
		Password: "app-password",
	}}, f.dialer.got)
	assert.Equal(t, []smtp.LoginParams{{
		Server:   smtp.Server{Host: "smtp.gmail.com", Port: 465, Security: domain.SMTPSecurityTLS},
		Username: "ana@gmail.com",
		Password: "app-password",
	}}, f.smtp.got)
}

func TestAddCustomAccount(t *testing.T) {
	f := newFixture()
	f.dialer.mailboxes = []imap.Mailbox{{Path: "INBOX", Role: role(domain.MailboxRoleInbox)}}

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{
		Email:        "ana@stint.dev",
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     "ana",
		Password:     "s3cret",
	})
	require.NoError(t, err)
	assert.Equal(t, domain.Account{
		ID:           1,
		Email:        "ana@stint.dev",
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     "ana",
		CreatedAt:    f.now,
	}, account)
	assert.Equal(t, map[string]string{"1": "s3cret"}, f.keychain.passwords)
	assert.Empty(t, f.finder.got, "given servers need no lookup")
}

func TestAddGmailAccountKeepsAGivenServer(t *testing.T) {
	f := newFixture()

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{
		Email:        "ana@googlemail.com",
		IMAPHost:     "imap.gmail.com",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		Username:     "ana@gmail.com",
		Password:     "app-password",
	})
	require.NoError(t, err)
	assert.Equal(t, "ana@gmail.com", account.Username)
}

func TestAddAccountRejectsBadParams(t *testing.T) {
	valid := AddAccountParams{
		Email:        "ana@stint.dev",
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Password:     "s3cret",
	}

	tests := []struct {
		name    string
		edit    func(p *AddAccountParams)
		message string
	}{
		{name: "no email", edit: func(p *AddAccountParams) { p.Email = " " }, message: "email is required"},
		{name: "not an email", edit: func(p *AddAccountParams) { p.Email = "ana" }, message: `email "ana" is not an email address`},
		{name: "email with a name", edit: func(p *AddAccountParams) { p.Email = "Ana <ana@stint.dev>" }, message: `email "Ana <ana@stint.dev>" is not an email address`},
		{name: "no password", edit: func(p *AddAccountParams) { p.Password = "" }, message: "password is required"},
		{name: "no port", edit: func(p *AddAccountParams) { p.IMAPPort = 0 }, message: "imap port must be between 1 and 65535"},
		{name: "port too large", edit: func(p *AddAccountParams) { p.IMAPPort = 65536 }, message: "imap port must be between 1 and 65535"},
		{name: "no security", edit: func(p *AddAccountParams) { p.IMAPSecurity = "" }, message: "imap security must be tls or starttls"},
		{name: "no smtp host", edit: func(p *AddAccountParams) { p.SMTPHost = " " }, message: "smtp host is required"},
		{name: "no smtp port", edit: func(p *AddAccountParams) { p.SMTPPort = 0 }, message: "smtp port must be between 1 and 65535"},
		{name: "no smtp security", edit: func(p *AddAccountParams) { p.SMTPSecurity = "" }, message: "smtp security must be tls or starttls"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			params := valid
			tt.edit(&params)

			_, err := f.service.AddAccount(t.Context(), params)
			assertAppErr(t, err, apperr.KindInvalid, tt.message)
			assert.Empty(t, f.dialer.got)
			assert.Empty(t, f.smtp.got)
			assert.Empty(t, f.store.accounts)
			assert.Empty(t, f.finder.got)
		})
	}
}

func TestAddAccountWrongPassword(t *testing.T) {
	f := newFixture()
	f.dialer.err = &imap.LoginError{Text: "[ALERT] Application-specific password required"}

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "wrong"})
	assertAppErr(t, err, apperr.KindInvalid, "Google refused the password. Use an App Password, not your Google password.")
	assert.Empty(t, f.store.accounts)
	assert.Empty(t, f.keychain.passwords)
	assert.Zero(t, f.sync.changes)
}

func TestAddAccountUnreachableServer(t *testing.T) {
	f := newFixture()
	f.dialer.err = fmt.Errorf("%w imap.gmail.com:993: dial tcp: no route to host", imap.ErrConnect)

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	assertAppErr(t, err, apperr.KindUnavailable, "Inbie can't reach imap.gmail.com. Check your internet connection and the server name.")
	assert.Empty(t, f.store.accounts)
}

func TestAddAccountCanceled(t *testing.T) {
	f := newFixture()
	f.dialer.err = fmt.Errorf("%w imap.gmail.com:993: %w", imap.ErrConnect, context.Canceled)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := f.service.AddAccount(ctx, AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.ErrorIs(t, err, context.Canceled)
	_, ok := errors.AsType[*apperr.Error](err)
	assert.False(t, ok, "a canceled call is not a refusal")
}

func TestAddAccountUnexpectedIMAPError(t *testing.T) {
	f := newFixture()
	f.dialer.err = errors.New("list mailboxes: imap: BAD unexpected")

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.EqualError(t, err, "check login to imap.gmail.com: list mailboxes: imap: BAD unexpected")
	_, ok := errors.AsType[*apperr.Error](err)
	assert.False(t, ok)
}

func TestAddAccountSMTPLoginFails(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		kind    apperr.Kind
		message string
	}{
		{
			name:    "wrong password",
			err:     &smtp.LoginError{Text: "5.7.8 Username and Password not accepted"},
			kind:    apperr.KindInvalid,
			message: "Google refused the password. Use an App Password, not your Google password.",
		},
		{
			name:    "unreachable",
			err:     fmt.Errorf("%w smtp.gmail.com:465: dial tcp: no route to host", smtp.ErrConnect),
			kind:    apperr.KindUnavailable,
			message: "Inbie can't reach smtp.gmail.com. Check your internet connection and the server name.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.smtp.err = tt.err

			_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
			assertAppErr(t, err, tt.kind, tt.message)
			assert.Len(t, f.dialer.got, 1, "the IMAP login is checked first")
			assert.Empty(t, f.store.accounts)
			assert.Empty(t, f.keychain.passwords)
		})
	}
}

func TestAddAccountChecksSMTPAfterIMAP(t *testing.T) {
	f := newFixture()
	f.dialer.err = &imap.LoginError{Text: "no"}

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "wrong"})
	require.Error(t, err)
	assert.Empty(t, f.smtp.got)
}

func TestAddGmailAccountWithHiddenMailboxes(t *testing.T) {
	tests := []struct {
		name      string
		mailboxes []imap.Mailbox
		hidden    string
	}{
		{name: "all mail", mailboxes: gmailMailboxes()[2:], hidden: "All Mail"},
		{name: "trash", mailboxes: gmailMailboxes()[:2], hidden: "Trash"},
		{name: "both", mailboxes: gmailMailboxes()[:1], hidden: "All Mail and Trash"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.dialer.mailboxes = tt.mailboxes

			_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
			assertAppErr(t, err, apperr.KindFailedPrecondition, "Gmail does not show "+tt.hidden+
				" over IMAP. In Gmail, open Settings, then See all settings, then Labels, and tick Show in IMAP for All Mail and Trash.")
			assert.Empty(t, f.store.accounts)
			assert.Empty(t, f.keychain.passwords)
		})
	}
}

func TestAddCustomAccountNeedsNoGmailMailboxes(t *testing.T) {
	f := newFixture()
	f.dialer.mailboxes = nil

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{
		Email:        "ana@stint.dev",
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     "mail.stint.dev",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Password:     "s3cret",
	})
	require.NoError(t, err)
}

func TestAddAccountExists(t *testing.T) {
	f := newFixture()

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.NoError(t, err)

	_, err = f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "other"})
	require.ErrorIs(t, err, ErrAccountExists)
	assert.Equal(t, map[string]string{"1": "app-password"}, f.keychain.passwords)
}

func TestAddAccountRollsBackWhenTheKeychainFails(t *testing.T) {
	f := newFixture()
	f.keychain.writeErr = fmt.Errorf("write password: %w", keychain.ErrInteractionNotAllowed)

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.ErrorIs(t, err, ErrPasswordNotSaved)
	require.ErrorIs(t, err, keychain.ErrInteractionNotAllowed)
	assertAppErr(t, err, apperr.KindInternal, ErrPasswordNotSaved.Message)
	assert.Empty(t, f.store.accounts)
}

func TestAddAccountReportsAFailedRollBack(t *testing.T) {
	f := newFixture()
	f.keychain.writeErr = keychain.ErrAuthFailed
	f.store.deleteErr = errors.New("disk I/O error")

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.ErrorIs(t, err, ErrPasswordNotSaved)
	require.ErrorContains(t, err, "delete account: disk I/O error")
}

func TestListAccounts(t *testing.T) {
	f := newFixture()
	f.store.accounts = []domain.Account{{ID: 1, Email: "ana@gmail.com"}, {ID: 2, Email: "ana@stint.dev"}}
	f.sync.statuses = map[domain.AccountID]domain.AccountStatus{
		2: {AccountID: 2, State: domain.SyncStateAuthFailed, Message: "The mail server refused the username or password."},
	}

	accounts, err := f.service.ListAccounts(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []AccountWithStatus{
		{Account: f.store.accounts[0], Status: domain.AccountStatus{AccountID: 1, State: domain.SyncStateSyncing}},
		{Account: f.store.accounts[1], Status: f.sync.statuses[2]},
	}, accounts)
}

func TestAddAccountDiscoversServers(t *testing.T) {
	f := newFixture()
	f.dialer.mailboxes = nil
	f.finder.servers = domain.MailServers{
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Provider:     domain.ProviderOther,
		Source:       domain.ServerSourceISPDB,
	}

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@stint.dev", Password: "s3cret"})
	require.NoError(t, err)

	want := domain.Account{
		ID:           1,
		Email:        "ana@stint.dev",
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     "ana@stint.dev",
		CreatedAt:    f.now,
	}
	assert.Equal(t, want, account)
	assert.Equal(t, []domain.Account{want}, f.store.accounts)
	assert.Equal(t, []string{"ana@stint.dev"}, f.finder.got)
	assert.Equal(t, []imap.LoginAndListMailboxesParams{{
		Server:   imap.Server{Host: "mail.stint.dev", Port: 143, Security: domain.IMAPSecuritySTARTTLS},
		Username: "ana@stint.dev",
		Password: "s3cret",
	}}, f.dialer.got, "it signs in to the servers it found")
	assert.Equal(t, []smtp.LoginParams{{
		Server:   smtp.Server{Host: "smtp.stint.dev", Port: 587, Security: domain.SMTPSecuritySTARTTLS},
		Username: "ana@stint.dev",
		Password: "s3cret",
	}}, f.smtp.got)
	assert.Equal(t, map[string]string{"1": "s3cret"}, f.keychain.passwords)
}

func TestAddAccountDiscoveryKeepsGivenUsernameAndSMTP(t *testing.T) {
	f := newFixture()

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{
		Email:        "ana@gmail.com",
		Username:     "ana.b@gmail.com",
		SMTPHost:     "smtp-relay.gmail.com",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Password:     "app-password",
	})
	require.NoError(t, err)
	assert.Equal(t, "imap.gmail.com", account.IMAPHost)
	assert.Equal(t, "ana.b@gmail.com", account.Username)
	assert.Equal(t, "smtp-relay.gmail.com", account.SMTPHost)
	assert.Equal(t, 587, account.SMTPPort)
}

func TestAddAccountDiscoveryFails(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		kind    apperr.Kind
		message string
	}{
		{
			name:    "not found",
			err:     autoconfig.ErrNotFound,
			kind:    apperr.KindNotFound,
			message: "Inbie couldn't find the mail servers for stint.dev. Enter them yourself.",
		},
		{
			name:    "microsoft",
			err:     autoconfig.ErrMicrosoftOAuth,
			kind:    apperr.KindFailedPrecondition,
			message: "This account needs Sign in with Microsoft, which Inbie doesn't support yet.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.finder.err = tt.err

			_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@stint.dev", Password: "s3cret"})
			assertAppErr(t, err, tt.kind, tt.message)
			assert.Empty(t, f.dialer.got)
			assert.Empty(t, f.store.accounts)
		})
	}
}

func TestRemoveAccount(t *testing.T) {
	f := newFixture()

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.NoError(t, err)

	require.NoError(t, f.service.RemoveAccount(t.Context(), account.ID))
	assert.Empty(t, f.store.accounts)
	assert.Empty(t, f.keychain.passwords)
	assert.Equal(t, 2, f.sync.changes, "sync stops on the removed account")

	require.ErrorIs(t, f.service.RemoveAccount(t.Context(), account.ID), ErrAccountNotFound)
	assert.Equal(t, 2, f.sync.changes)
}

func TestRemoveAccountWithoutPassword(t *testing.T) {
	f := newFixture()
	f.store.accounts = []domain.Account{{ID: 3, Email: "ana@gmail.com"}}

	require.NoError(t, f.service.RemoveAccount(t.Context(), 3))
	assert.Empty(t, f.store.accounts)
}

func TestRemoveAccountReportsAKeychainFailure(t *testing.T) {
	f := newFixture()

	account, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	require.NoError(t, err)
	f.keychain.deleteErr = keychain.ErrInteractionNotAllowed

	err = f.service.RemoveAccount(t.Context(), account.ID)
	require.ErrorIs(t, err, ErrPasswordNotDeleted)
	require.ErrorIs(t, err, keychain.ErrInteractionNotAllowed)
	assert.Empty(t, f.store.accounts, "the account is removed")
}

func TestRemoveAccountStoreFailure(t *testing.T) {
	f := newFixture()
	f.keychain.passwords["1"] = "app-password"
	f.store.deleteErr = errors.New("disk I/O error")

	require.EqualError(t, f.service.RemoveAccount(t.Context(), 1), "delete account: disk I/O error")
	assert.Equal(t, map[string]string{"1": "app-password"}, f.keychain.passwords, "the password stays with the account")
}
