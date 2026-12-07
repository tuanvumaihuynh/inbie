package account

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

type fakeStore struct {
	accounts []domain.Account
	nextID   domain.AccountID

	createErr error
	deleteErr error
}

func (f *fakeStore) CreateAccount(_ context.Context, account domain.Account) (domain.AccountID, error) {
	if f.createErr != nil {
		return 0, f.createErr
	}

	for _, a := range f.accounts {
		if a.Email == account.Email {
			return 0, domain.ErrAccountExists
		}
	}

	f.nextID++
	account.ID = f.nextID
	f.accounts = append(f.accounts, account)

	return account.ID, nil
}

func (f *fakeStore) GetAccountByID(_ context.Context, id domain.AccountID) (domain.Account, error) {
	for _, a := range f.accounts {
		if a.ID == id {
			return a, nil
		}
	}

	return domain.Account{}, domain.ErrAccountNotFound
}

func (f *fakeStore) ListAccounts(context.Context) ([]domain.Account, error) {
	return f.accounts, nil
}

func (f *fakeStore) UpdateAccountSignature(_ context.Context, id domain.AccountID, signature string) error {
	for i, a := range f.accounts {
		if a.ID == id {
			f.accounts[i].Signature = signature
			return nil
		}
	}

	return domain.ErrAccountNotFound
}

func (f *fakeStore) DeleteAccount(_ context.Context, id domain.AccountID) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}

	for i, a := range f.accounts {
		if a.ID == id {
			f.accounts = append(f.accounts[:i], f.accounts[i+1:]...)
			return nil
		}
	}

	return domain.ErrAccountNotFound
}

type fakeKeychain struct {
	passwords map[string]string

	writeErr  error
	deleteErr error
}

func (f *fakeKeychain) WritePassword(account, password string) error {
	if f.writeErr != nil {
		return f.writeErr
	}

	f.passwords[account] = password

	return nil
}

func (f *fakeKeychain) DeletePassword(account string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}

	if _, ok := f.passwords[account]; !ok {
		return fmt.Errorf("delete password: %w", keychain.ErrNotFound)
	}

	delete(f.passwords, account)

	return nil
}

type fakeDialer struct {
	mailboxes []imap.Mailbox
	err       error
	// hang makes a login wait until its context ends.
	hang bool

	got []imap.LoginAndListMailboxesParams
}

func (f *fakeDialer) LoginAndListMailboxes(ctx context.Context, params imap.LoginAndListMailboxesParams) ([]imap.Mailbox, error) {
	f.got = append(f.got, params)
	if f.hang {
		<-ctx.Done()

		return nil, fmt.Errorf("select inbox: %w", ctx.Err())
	}

	return f.mailboxes, f.err
}

type fakeSMTPDialer struct {
	err error

	got []smtp.LoginParams
}

func (f *fakeSMTPDialer) CheckLogin(_ context.Context, params smtp.LoginParams) error {
	f.got = append(f.got, params)
	return f.err
}

type fakeFinder struct {
	servers domain.MailServers
	err     error

	got []string
}

func (f *fakeFinder) FindServers(_ context.Context, email string) (domain.MailServers, error) {
	f.got = append(f.got, email)
	if f.err != nil {
		return domain.MailServers{}, f.err
	}

	servers := f.servers
	servers.Username = email

	return servers, nil
}

var gmailServers = domain.MailServers{
	IMAPHost:     "imap.gmail.com",
	IMAPPort:     993,
	IMAPSecurity: domain.IMAPSecurityTLS,
	SMTPHost:     "smtp.gmail.com",
	SMTPPort:     465,
	SMTPSecurity: domain.SMTPSecurityTLS,
	Provider:     domain.ProviderGmail,
	Source:       domain.ServerSourcePreset,
}

type fakeSyncService struct {
	changes  int
	statuses map[domain.AccountID]domain.AccountStatus
	restarts []domain.AccountID
}

func (f *fakeSyncService) AccountsChanged() {
	f.changes++
}

func (f *fakeSyncService) AccountStatus(id domain.AccountID) domain.AccountStatus {
	if st, ok := f.statuses[id]; ok {
		return st
	}

	return domain.AccountStatus{AccountID: id, State: domain.SyncStateSyncing}
}

func (f *fakeSyncService) RestartAccount(id domain.AccountID) {
	f.restarts = append(f.restarts, id)
}

type fixture struct {
	store    *fakeStore
	keychain *fakeKeychain
	dialer   *fakeDialer
	smtp     *fakeSMTPDialer
	finder   *fakeFinder
	sync     *fakeSyncService
	service  *Service
	now      time.Time
}

func newFixture() *fixture {
	f := &fixture{
		store:    &fakeStore{},
		keychain: &fakeKeychain{passwords: map[string]string{}},
		dialer:   &fakeDialer{mailboxes: gmailMailboxes()},
		smtp:     &fakeSMTPDialer{},
		finder:   &fakeFinder{servers: gmailServers},
		sync:     &fakeSyncService{},
		now:      time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
	}
	f.service = New(f.store, f.keychain, f.dialer, f.smtp, f.finder, f.sync)
	f.service.now = func() time.Time { return f.now.Add(123456 * time.Nanosecond) }

	return f
}

func role(r domain.MailboxRole) *domain.MailboxRole {
	return &r
}

func gmailMailboxes() []imap.Mailbox {
	return []imap.Mailbox{
		{Path: "INBOX", Role: role(domain.MailboxRoleInbox)},
		{Path: "[Gmail]/All Mail", Role: role(domain.MailboxRoleAll)},
		{Path: "[Gmail]/Trash", Role: role(domain.MailboxRoleTrash)},
	}
}

func assertAppErr(t *testing.T, err error, kind apperr.Kind, message string) {
	t.Helper()

	appErr, ok := errors.AsType[*apperr.Error](err)
	require.True(t, ok, err)
	assert.Equal(t, kind, appErr.Kind)
	assert.Equal(t, message, appErr.Message)
}
