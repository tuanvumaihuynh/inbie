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
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

// KeychainService is the keychain service that holds the account passwords, each under
// its account ID.
const KeychainService = "dev.vumht.inbie.account"

// The errors the service returns to clients.
var (
	ErrAccountNotFound    = apperr.NotFound("account not found")
	ErrAccountExists      = apperr.Conflict("an account with this email already exists")
	ErrPasswordNotSaved   = apperr.Internal("the password could not be saved in the keychain, so the account was not added")
	ErrPasswordNotDeleted = apperr.Internal("the account was removed, but its password could not be deleted from the keychain")
)

// loginCheckTimeout limits the login check, so a server that stops answering does not
// hold AddAccount.
const loginCheckTimeout = time.Minute

// AccountStore keeps the accounts.
type AccountStore interface {
	CreateAccount(ctx context.Context, account domain.Account) (domain.AccountID, error)
	ListAccounts(ctx context.Context) ([]domain.Account, error)
	DeleteAccount(ctx context.Context, id domain.AccountID) error
}

// Keychain keeps the account passwords.
type Keychain interface {
	WritePassword(account, password string) error
	DeletePassword(account string) error
}

// IMAPDialer checks a login on an IMAP server.
type IMAPDialer interface {
	LoginAndListMailboxes(ctx context.Context, params imap.LoginAndListMailboxesParams) ([]imap.Mailbox, error)
}

// SMTPDialer checks a login on an SMTP server.
type SMTPDialer interface {
	CheckLogin(ctx context.Context, params smtp.LoginParams) error
}

// SyncService syncs the accounts' mail.
type SyncService interface {
	// AccountsChanged starts the sync of added accounts and stops that of removed ones.
	AccountsChanged()
}

// Service adds, lists and removes the IMAP accounts.
type Service struct {
	accountStore AccountStore
	keychain     Keychain
	imapDialer   IMAPDialer
	smtpDialer   SMTPDialer
	syncService  SyncService
	now          func() time.Time
}

// New creates the account service.
func New(accountStore AccountStore, keychain Keychain, imapDialer IMAPDialer, smtpDialer SMTPDialer, syncService SyncService) *Service {
	return &Service{
		accountStore: accountStore,
		keychain:     keychain,
		imapDialer:   imapDialer,
		smtpDialer:   smtpDialer,
		syncService:  syncService,
		now:          time.Now,
	}
}

// AddAccountParams is an account to add. A Gmail address with no IMAPHost gets Gmail's
// IMAP server, a Gmail account with no SMTPHost Gmail's SMTP server, and an empty
// Username is the email.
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

// ListAccounts returns every account, by email.
func (s *Service) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	accounts, err := s.accountStore.ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	return accounts, nil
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

func (s *Service) checkLogin(ctx context.Context, account domain.Account, password string) error {
	checkCtx, cancel := context.WithTimeout(ctx, loginCheckTimeout)
	defer cancel()

	mailboxes, err := s.imapDialer.LoginAndListMailboxes(checkCtx, imap.LoginAndListMailboxesParams{
		Server: imap.Server{
			Host:     account.IMAPHost,
			Port:     account.IMAPPort,
			Security: account.IMAPSecurity,
		},
		Username: account.Username,
		Password: password,
	})
	if err != nil {
		if loginErr, ok := errors.AsType[*imap.LoginError](err); ok {
			return apperr.Invalid("the IMAP server refused the username or password: " + loginErr.Text)
		}

		if ctx.Err() != nil {
			return fmt.Errorf("check login: %w", err)
		}

		if errors.Is(err, imap.ErrConnect) {
			return apperr.Unavailable(err.Error())
		}

		if checkCtx.Err() != nil {
			return apperr.Unavailable(fmt.Sprintf("the IMAP server %s did not answer within %s", account.IMAPHost, loginCheckTimeout))
		}

		return fmt.Errorf("check login: %w", err)
	}

	if account.IsGmail() {
		if err := checkGmailMailboxes(mailboxes); err != nil {
			return err
		}
	}

	return s.checkSMTPLogin(checkCtx, ctx, account, password)
}

func (s *Service) checkSMTPLogin(checkCtx, ctx context.Context, account domain.Account, password string) error {
	err := s.smtpDialer.CheckLogin(checkCtx, smtp.LoginParams{
		Server: smtp.Server{
			Host:     account.SMTPHost,
			Port:     account.SMTPPort,
			Security: account.SMTPSecurity,
		},
		Username: account.Username,
		Password: password,
	})
	if err == nil {
		return nil
	}

	if loginErr, ok := errors.AsType[*smtp.LoginError](err); ok {
		return apperr.Invalid("the SMTP server refused the username or password: " + loginErr.Text)
	}

	if ctx.Err() != nil {
		return fmt.Errorf("check smtp login: %w", err)
	}

	if errors.Is(err, smtp.ErrConnect) {
		return apperr.Unavailable(err.Error())
	}

	if checkCtx.Err() != nil {
		return apperr.Unavailable(fmt.Sprintf("the SMTP server %s did not answer within %s", account.SMTPHost, loginCheckTimeout))
	}

	return fmt.Errorf("check smtp login: %w", err)
}

// checkGmailMailboxes checks that Gmail shows All Mail and Trash over IMAP, since sync
// reads mail from those two.
func checkGmailMailboxes(mailboxes []imap.Mailbox) error {
	if problem := GmailMailboxesProblem(mailboxes); problem != "" {
		return apperr.FailedPrecondition(problem)
	}

	return nil
}

// GmailMailboxesProblem says how to show All Mail and Trash over IMAP when Gmail lists
// one of them as hidden, and returns an empty string when both are shown.
func GmailMailboxesProblem(mailboxes []imap.Mailbox) string {
	found := map[domain.MailboxRole]bool{}
	for _, mailbox := range mailboxes {
		if mailbox.Role != nil {
			found[*mailbox.Role] = true
		}
	}

	var hidden []string
	if !found[domain.MailboxRoleAll] {
		hidden = append(hidden, "All Mail")
	}

	if !found[domain.MailboxRoleTrash] {
		hidden = append(hidden, "Trash")
	}

	if len(hidden) == 0 {
		return ""
	}

	return fmt.Sprintf(
		"Gmail does not show %s over IMAP. In Gmail, open Settings, then See all settings, then Labels, and tick Show in IMAP for All Mail and Trash.",
		strings.Join(hidden, " and "),
	)
}

var gmailDomains = []string{"gmail.com", "googlemail.com"}

func isGmailAddress(email string) bool {
	_, domainPart, ok := strings.Cut(email, "@")
	if !ok {
		return false
	}

	for _, d := range gmailDomains {
		if strings.EqualFold(domainPart, d) {
			return true
		}
	}

	return false
}

// accountFromParams checks params and fills in Gmail's server and the username.
func accountFromParams(params AddAccountParams) (domain.Account, error) {
	email := strings.TrimSpace(params.Email)
	if email == "" {
		return domain.Account{}, apperr.Invalid("email is required")
	}

	if addr, err := mail.ParseAddress(email); err != nil || addr.Name != "" || addr.Address != email {
		return domain.Account{}, apperr.Invalid(fmt.Sprintf("email %q is not an email address", params.Email))
	}

	if params.Password == "" {
		return domain.Account{}, apperr.Invalid("password is required")
	}

	account := domain.Account{
		Email:        email,
		IMAPHost:     strings.TrimSpace(params.IMAPHost),
		IMAPPort:     params.IMAPPort,
		IMAPSecurity: params.IMAPSecurity,
		Username:     strings.TrimSpace(params.Username),
	}
	if account.Username == "" {
		account.Username = email
	}

	if account.IMAPHost == "" {
		if !isGmailAddress(email) {
			return domain.Account{}, apperr.Invalid("imap host is required")
		}

		account.IMAPHost = domain.GmailIMAPHost
		account.IMAPPort = 993
		account.IMAPSecurity = domain.IMAPSecurityTLS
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
