package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

type fakeAccountService struct {
	accounts []domain.Account
	statuses []domain.AccountStatus
	servers  domain.MailServers
	err      error

	added      []account.AddAccountParams
	removed    []domain.AccountID
	discovered []string
	updated    []account.UpdateAccountPasswordParams
	signatures []account.UpdateAccountSignatureParams
}

func (f *fakeAccountService) ListAccounts(context.Context) ([]account.AccountWithStatus, error) {
	if f.err != nil {
		return nil, f.err
	}

	res := make([]account.AccountWithStatus, len(f.accounts))
	for i, a := range f.accounts {
		res[i] = account.AccountWithStatus{Account: a, Status: f.statuses[i]}
	}

	return res, nil
}

func (f *fakeAccountService) DiscoverServers(_ context.Context, email string) (domain.MailServers, error) {
	f.discovered = append(f.discovered, email)

	return f.servers, f.err
}

func (f *fakeAccountService) UpdateAccountPassword(_ context.Context, params account.UpdateAccountPasswordParams) (account.AccountWithStatus, error) {
	f.updated = append(f.updated, params)
	if f.err != nil {
		return account.AccountWithStatus{}, f.err
	}

	return account.AccountWithStatus{Account: f.accounts[0], Status: f.statuses[0]}, nil
}

func (f *fakeAccountService) AddAccount(_ context.Context, params account.AddAccountParams) (domain.Account, error) {
	f.added = append(f.added, params)
	if f.err != nil {
		return domain.Account{}, f.err
	}

	return f.accounts[0], nil
}

func (f *fakeAccountService) RemoveAccount(_ context.Context, id domain.AccountID) error {
	f.removed = append(f.removed, id)
	return f.err
}

func (f *fakeAccountService) UpdateAccountSignature(_ context.Context, params account.UpdateAccountSignatureParams) (account.AccountWithStatus, error) {
	f.signatures = append(f.signatures, params)
	if f.err != nil {
		return account.AccountWithStatus{}, f.err
	}

	a := f.accounts[0]
	a.Signature = params.Signature

	return account.AccountWithStatus{Account: a, Status: f.statuses[0]}, nil
}

var testAccount = domain.Account{
	ID:           42,
	Email:        "ana@gmail.com",
	IMAPHost:     "imap.gmail.com",
	IMAPPort:     993,
	IMAPSecurity: domain.IMAPSecurityTLS,
	SMTPHost:     "smtp.gmail.com",
	SMTPPort:     465,
	SMTPSecurity: domain.SMTPSecurityTLS,
	Username:     "ana@gmail.com",
	CreatedAt:    time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
}

func newAccountHandler(service *fakeAccountService) (accountHandler, *bytes.Buffer) {
	var logs bytes.Buffer

	return accountHandler{
		logger:         slog.New(slog.NewTextHandler(&logs, nil)),
		accountService: service,
	}, &logs
}

func TestListAccounts(t *testing.T) {
	handler, _ := newAccountHandler(&fakeAccountService{
		accounts: []domain.Account{testAccount},
		statuses: []domain.AccountStatus{{AccountID: 42, State: domain.SyncStateAuthFailed, Message: "Google refused the password."}},
	})

	res, err := handler.ListAccounts(t.Context(), &inbiev1.ListAccountsRequest{})
	require.NoError(t, err)
	require.Len(t, res.GetAccounts(), 1)

	got := res.GetAccounts()[0]
	assert.Equal(t, "42", got.GetId())
	assert.Equal(t, "ana@gmail.com", got.GetEmail())
	assert.Equal(t, "imap.gmail.com", got.GetImapHost())
	assert.Equal(t, int32(993), got.GetImapPort())
	assert.Equal(t, inbiev1.ImapSecurity_IMAP_SECURITY_TLS, got.GetImapSecurity())
	assert.Equal(t, "smtp.gmail.com", got.GetSmtpHost())
	assert.Equal(t, int32(465), got.GetSmtpPort())
	assert.Equal(t, inbiev1.SmtpSecurity_SMTP_SECURITY_TLS, got.GetSmtpSecurity())
	assert.Equal(t, "ana@gmail.com", got.GetUsername())
	assert.Equal(t, testAccount.CreatedAt, got.GetCreatedAt().AsTime())
	assert.Equal(t, inbiev1.AccountStatus_ACCOUNT_STATUS_AUTH_FAILED, got.GetStatus())
	assert.Equal(t, "Google refused the password.", got.GetStatusMessage())
}

func TestListAccountsEmpty(t *testing.T) {
	handler, _ := newAccountHandler(&fakeAccountService{})

	res, err := handler.ListAccounts(t.Context(), &inbiev1.ListAccountsRequest{})
	require.NoError(t, err)
	assert.Empty(t, res.GetAccounts())
}

func TestAddAccount(t *testing.T) {
	service := &fakeAccountService{accounts: []domain.Account{testAccount}}
	handler, _ := newAccountHandler(service)

	res, err := handler.AddAccount(t.Context(), &inbiev1.AddAccountRequest{
		Email:        "ana@stint.dev",
		ImapHost:     "mail.stint.dev",
		ImapPort:     143,
		ImapSecurity: inbiev1.ImapSecurity_IMAP_SECURITY_STARTTLS,
		SmtpHost:     "mail.stint.dev",
		SmtpPort:     587,
		SmtpSecurity: inbiev1.SmtpSecurity_SMTP_SECURITY_STARTTLS,
		Username:     "ana",
		Password:     "s3cret",
	})
	require.NoError(t, err)
	assert.Equal(t, "42", res.GetAccount().GetId())
	assert.Equal(t, inbiev1.AccountStatus_ACCOUNT_STATUS_SYNCING, res.GetAccount().GetStatus())
	assert.Equal(t, []account.AddAccountParams{{
		Email:        "ana@stint.dev",
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "mail.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     "ana",
		Password:     "s3cret",
	}}, service.added)

	_, err = handler.AddAccount(t.Context(), &inbiev1.AddAccountRequest{Email: "ana@gmail.com"})
	require.NoError(t, err)
	assert.Equal(t, domain.IMAPSecurity(""), service.added[1].IMAPSecurity, "unspecified security is empty")
	assert.Equal(t, domain.SMTPSecurity(""), service.added[1].SMTPSecurity)
}

func TestRemoveAccount(t *testing.T) {
	service := &fakeAccountService{}
	handler, _ := newAccountHandler(service)

	_, err := handler.RemoveAccount(t.Context(), &inbiev1.RemoveAccountRequest{Id: "42"})
	require.NoError(t, err)
	assert.Equal(t, []domain.AccountID{42}, service.removed)
}

func TestRemoveAccountRejectsBadIDs(t *testing.T) {
	for _, id := range []string{"", "abc", "0", "-1", "1.5", "9223372036854775808"} {
		service := &fakeAccountService{}
		handler, _ := newAccountHandler(service)

		_, err := handler.RemoveAccount(t.Context(), &inbiev1.RemoveAccountRequest{Id: id})
		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), id)
		assert.Empty(t, service.removed)
	}
}

func TestDiscoverServers(t *testing.T) {
	service := &fakeAccountService{servers: domain.MailServers{
		IMAPHost:     "imap.gmail.com",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     "smtp.gmail.com",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Username:     "ana@stint.dev",
		Provider:     domain.ProviderGmail,
		Source:       domain.ServerSourceMX,
	}}
	handler, _ := newAccountHandler(service)

	res, err := handler.DiscoverServers(t.Context(), &inbiev1.DiscoverServersRequest{Email: "ana@stint.dev"})
	require.NoError(t, err)
	assert.True(t, proto.Equal(&inbiev1.DiscoverServersResponse{
		ImapHost:     "imap.gmail.com",
		ImapPort:     993,
		ImapSecurity: inbiev1.ImapSecurity_IMAP_SECURITY_TLS,
		SmtpHost:     "smtp.gmail.com",
		SmtpPort:     465,
		SmtpSecurity: inbiev1.SmtpSecurity_SMTP_SECURITY_TLS,
		Username:     "ana@stint.dev",
		Provider:     inbiev1.DiscoverServersResponse_PROVIDER_GMAIL,
		Source:       inbiev1.DiscoverServersResponse_SOURCE_MX,
	}, res), "%v", res)
	assert.Equal(t, []string{"ana@stint.dev"}, service.discovered)
}

func TestDiscoverServersErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code connect.Code
	}{
		{name: "not found", err: apperr.NotFound("Inbie couldn't find the mail servers for stint.dev. Enter them yourself."), code: connect.CodeNotFound},
		{name: "microsoft", err: account.ErrMicrosoftOAuth, code: connect.CodeFailedPrecondition},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, _ := newAccountHandler(&fakeAccountService{err: tt.err})

			_, err := handler.DiscoverServers(t.Context(), &inbiev1.DiscoverServersRequest{Email: "ana@stint.dev"})
			assert.Equal(t, tt.code, connect.CodeOf(err))
			assert.Equal(t, tt.err.Error(), connectMessage(t, err))
		})
	}
}

func connectMessage(t *testing.T, err error) string {
	t.Helper()

	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)

	return connectErr.Message()
}

func TestUpdateAccountPassword(t *testing.T) {
	service := &fakeAccountService{
		accounts: []domain.Account{testAccount},
		statuses: []domain.AccountStatus{{AccountID: 42, State: domain.SyncStateSyncing}},
	}
	handler, _ := newAccountHandler(service)

	res, err := handler.UpdateAccountPassword(t.Context(), &inbiev1.UpdateAccountPasswordRequest{Id: "42", Password: "new-password"})
	require.NoError(t, err)
	assert.Equal(t, "42", res.GetAccount().GetId())
	assert.Equal(t, inbiev1.AccountStatus_ACCOUNT_STATUS_SYNCING, res.GetAccount().GetStatus())
	assert.Equal(t, []account.UpdateAccountPasswordParams{{ID: 42, Password: "new-password"}}, service.updated)

	_, err = handler.UpdateAccountPassword(t.Context(), &inbiev1.UpdateAccountPasswordRequest{Id: "abc", Password: "new-password"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Len(t, service.updated, 1)
}

func TestUpdateAccountPasswordWrongPassword(t *testing.T) {
	handler, _ := newAccountHandler(&fakeAccountService{
		err: apperr.Invalid("Google refused the password. Use an App Password, not your Google password."),
	})

	_, err := handler.UpdateAccountPassword(t.Context(), &inbiev1.UpdateAccountPasswordRequest{Id: "42", Password: "wrong"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Equal(t, "Google refused the password. Use an App Password, not your Google password.", connectMessage(t, err))
}

func TestAccountHandlerMapsErrors(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		code    connect.Code
		message string
		logged  bool
	}{
		{
			name:    "invalid",
			err:     apperr.Invalid("the IMAP server refused the username or password: Invalid credentials"),
			code:    connect.CodeInvalidArgument,
			message: "the IMAP server refused the username or password: Invalid credentials",
		},
		{
			name:    "not found",
			err:     fmt.Errorf("remove: %w", account.ErrAccountNotFound),
			code:    connect.CodeNotFound,
			message: "account not found",
		},
		{
			name:    "exists",
			err:     account.ErrAccountExists,
			code:    connect.CodeAlreadyExists,
			message: "an account with this email already exists",
		},
		{
			name:    "gmail mailboxes hidden",
			err:     apperr.FailedPrecondition("Gmail does not show Trash over IMAP."),
			code:    connect.CodeFailedPrecondition,
			message: "Gmail does not show Trash over IMAP.",
		},
		{
			name:    "unreachable",
			err:     apperr.Unavailable("connect to the IMAP server imap.gmail.com:993: no route to host"),
			code:    connect.CodeUnavailable,
			message: "connect to the IMAP server imap.gmail.com:993: no route to host",
		},
		{
			name:    "keychain failure",
			err:     fmt.Errorf("%w: %w", account.ErrPasswordNotDeleted, errors.New("keychain status -25291")),
			code:    connect.CodeInternal,
			message: account.ErrPasswordNotDeleted.Message,
			logged:  true,
		},
		{
			name:    "canceled",
			err:     fmt.Errorf("check login: %w", context.Canceled),
			code:    connect.CodeCanceled,
			message: "check login: context canceled",
		},
		{
			name:    "deadline exceeded",
			err:     fmt.Errorf("check login: %w", context.DeadlineExceeded),
			code:    connect.CodeDeadlineExceeded,
			message: "check login: context deadline exceeded",
		},
		{
			name:    "unexpected",
			err:     errors.New("create account: disk I/O error"),
			code:    connect.CodeInternal,
			logged:  true,
			message: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, logs := newAccountHandler(&fakeAccountService{err: tt.err})

			_, listErr := handler.ListAccounts(t.Context(), &inbiev1.ListAccountsRequest{})
			_, addErr := handler.AddAccount(t.Context(), &inbiev1.AddAccountRequest{})
			_, removeErr := handler.RemoveAccount(t.Context(), &inbiev1.RemoveAccountRequest{Id: "1"})
			_, discoverErr := handler.DiscoverServers(t.Context(), &inbiev1.DiscoverServersRequest{})
			_, updateErr := handler.UpdateAccountPassword(t.Context(), &inbiev1.UpdateAccountPasswordRequest{Id: "1"})

			for operation, err := range map[string]error{
				"list accounts":           listErr,
				"add account":             addErr,
				"remove account":          removeErr,
				"discover servers":        discoverErr,
				"update account password": updateErr,
			} {
				var connectErr *connect.Error
				require.ErrorAs(t, err, &connectErr)
				assert.Equal(t, tt.code, connectErr.Code())

				message := tt.message
				if message == "" {
					message = operation + " failed"
				}
				assert.Equal(t, message, connectErr.Message())
			}

			if tt.logged {
				assert.Equal(t, 5, bytes.Count(logs.Bytes(), []byte("request failed")))
				assert.Contains(t, logs.String(), tt.err.Error())
			} else {
				assert.Empty(t, logs.String())
			}
		})
	}
}

func TestUpdateAccountSignature(t *testing.T) {
	service := &fakeAccountService{
		accounts: []domain.Account{testAccount},
		statuses: []domain.AccountStatus{{AccountID: 42, State: domain.SyncStateOK}},
	}
	handler, _ := newAccountHandler(service)

	res, err := handler.UpdateAccountSignature(t.Context(), &inbiev1.UpdateAccountSignatureRequest{Id: "42", Signature: "Ana"})
	require.NoError(t, err)
	assert.Equal(t, "Ana", res.GetAccount().GetSignature())
	assert.Equal(t, inbiev1.AccountStatus_ACCOUNT_STATUS_OK, res.GetAccount().GetStatus())
	assert.Equal(t, []account.UpdateAccountSignatureParams{{ID: 42, Signature: "Ana"}}, service.signatures)

	_, err = handler.UpdateAccountSignature(t.Context(), &inbiev1.UpdateAccountSignatureRequest{Id: "ana"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	service.err = account.ErrAccountNotFound
	_, err = handler.UpdateAccountSignature(t.Context(), &inbiev1.UpdateAccountSignatureRequest{Id: "42"})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}
