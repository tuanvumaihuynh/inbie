package account

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
)

// AccountWithStatus is an account and how its sync goes.
type AccountWithStatus struct {
	Account domain.Account
	Status  domain.AccountStatus
}

// AddAccountParams is an account to add. With no IMAPHost the servers are found from
// the email, and the found username serves when Username is empty. A Gmail account with
// no SMTPHost gets Gmail's SMTP server, and an empty Username is the email.
type AddAccountParams struct {
	Email        string
	IMAPHost     string
	IMAPPort     int
	IMAPSecurity domain.IMAPSecurity
	Username     string
	Password     string
	SMTPHost     string
	SMTPPort     int
	SMTPSecurity domain.SMTPSecurity
}

// AddAccount logs in to the account's IMAP and SMTP servers, then saves the account and
// its password. Nothing is saved when a login fails.
func (s *Service) AddAccount(ctx context.Context, params AddAccountParams) (domain.Account, error) {
	email, err := checkEmail(params.Email)
	if err != nil {
		return domain.Account{}, err
	}

	if params.Password == "" {
		return domain.Account{}, apperr.Invalid("password is required")
	}

	params.Email = email
	if strings.TrimSpace(params.IMAPHost) == "" {
		servers, err := s.DiscoverServers(ctx, email)
		if err != nil {
			return domain.Account{}, err
		}

		params = withServers(params, servers)
	}

	account, err := accountFromParams(params)
	if err != nil {
		return domain.Account{}, err
	}

	if err := s.checkLogin(ctx, account, params.Password); err != nil {
		return domain.Account{}, err
	}

	// The store keeps milliseconds, so the account returned here matches a later read.
	account.CreatedAt = s.now().UTC().Truncate(time.Millisecond)
	account.ID, err = s.accountStore.CreateAccount(ctx, account)
	if err != nil {
		if errors.Is(err, domain.ErrAccountExists) {
			return domain.Account{}, ErrAccountExists
		}

		return domain.Account{}, fmt.Errorf("create account: %w", err)
	}

	if err := s.keychain.WritePassword(KeychainAccount(account.ID), params.Password); err != nil {
		err = fmt.Errorf("%w: %w", ErrPasswordNotSaved, err)
		if deleteErr := s.accountStore.DeleteAccount(context.WithoutCancel(ctx), account.ID); deleteErr != nil {
			err = errors.Join(err, fmt.Errorf("delete account: %w", deleteErr))
		}

		return domain.Account{}, err
	}

	s.syncService.AccountsChanged()

	return account, nil
}

// ListAccounts returns every account, by email, with how its sync goes.
func (s *Service) ListAccounts(ctx context.Context) ([]AccountWithStatus, error) {
	accounts, err := s.accountStore.ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	res := make([]AccountWithStatus, len(accounts))
	for i, a := range accounts {
		res[i] = AccountWithStatus{Account: a, Status: s.syncService.AccountStatus(a.ID)}
	}

	return res, nil
}

// RemoveAccount deletes the account with id, its mail, and its password.
func (s *Service) RemoveAccount(ctx context.Context, id domain.AccountID) error {
	if err := s.accountStore.DeleteAccount(ctx, id); err != nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			return ErrAccountNotFound
		}

		return fmt.Errorf("delete account: %w", err)
	}

	s.syncService.AccountsChanged()

	// An account ID is never given again, so a password left behind can never belong to
	// another account.
	if err := s.keychain.DeletePassword(KeychainAccount(id)); err != nil {
		if errors.Is(err, keychain.ErrNotFound) {
			return nil
		}

		return fmt.Errorf("%w: %w", ErrPasswordNotDeleted, err)
	}

	return nil
}

// withServers fills params with the servers found for its email. A username given
// stays, and so does an SMTP server given.
func withServers(params AddAccountParams, servers domain.MailServers) AddAccountParams {
	params.IMAPHost = servers.IMAPHost
	params.IMAPPort = servers.IMAPPort
	params.IMAPSecurity = servers.IMAPSecurity
	if strings.TrimSpace(params.Username) == "" {
		params.Username = servers.Username
	}

	if strings.TrimSpace(params.SMTPHost) == "" {
		params.SMTPHost = servers.SMTPHost
		params.SMTPPort = servers.SMTPPort
		params.SMTPSecurity = servers.SMTPSecurity
	}

	return params
}

// checkEmail trims email and checks that it is a bare address.
func checkEmail(email string) (string, error) {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return "", apperr.Invalid("email is required")
	}

	if addr, err := mail.ParseAddress(trimmed); err != nil || addr.Name != "" || addr.Address != trimmed {
		return "", apperr.Invalid(fmt.Sprintf("email %q is not an email address", email))
	}

	return trimmed, nil
}

// accountFromParams checks params, with the email already checked, and fills in Gmail's
// SMTP server and the username.
func accountFromParams(params AddAccountParams) (domain.Account, error) {
	account := domain.Account{
		Email:        params.Email,
		IMAPHost:     strings.TrimSpace(params.IMAPHost),
		IMAPPort:     params.IMAPPort,
		IMAPSecurity: params.IMAPSecurity,
		Username:     strings.TrimSpace(params.Username),
	}
	if account.Username == "" {
		account.Username = params.Email
	}

	if account.IMAPHost == "" {
		return domain.Account{}, apperr.Invalid("imap host is required")
	}

	if account.IMAPPort < 1 || account.IMAPPort > 65535 {
		return domain.Account{}, apperr.Invalid("imap port must be between 1 and 65535")
	}

	if account.IMAPSecurity != domain.IMAPSecurityTLS && account.IMAPSecurity != domain.IMAPSecuritySTARTTLS {
		return domain.Account{}, apperr.Invalid("imap security must be tls or starttls")
	}

	account.SMTPHost = strings.TrimSpace(params.SMTPHost)
	account.SMTPPort = params.SMTPPort
	account.SMTPSecurity = params.SMTPSecurity
	if account.SMTPHost == "" {
		if !account.IsGmail() {
			return domain.Account{}, apperr.Invalid("smtp host is required")
		}

		account.SMTPHost = domain.GmailSMTPHost
		account.SMTPPort = 465
		account.SMTPSecurity = domain.SMTPSecurityTLS
	}

	if account.SMTPPort < 1 || account.SMTPPort > 65535 {
		return domain.Account{}, apperr.Invalid("smtp port must be between 1 and 65535")
	}

	if account.SMTPSecurity != domain.SMTPSecurityTLS && account.SMTPSecurity != domain.SMTPSecuritySTARTTLS {
		return domain.Account{}, apperr.Invalid("smtp security must be tls or starttls")
	}

	return account, nil
}

// KeychainAccount is the keychain account name of the account with id.
func KeychainAccount(id domain.AccountID) string {
	return strconv.FormatInt(int64(id), 10)
}
