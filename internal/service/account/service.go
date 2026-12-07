package account

import (
	"context"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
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
	ErrPasswordNotUpdated = apperr.Internal("the password works, but it could not be saved in the keychain")
	ErrPasswordNotDeleted = apperr.Internal("the account was removed, but its password could not be deleted from the keychain")
	ErrMicrosoftOAuth     = apperr.FailedPrecondition("This account needs Sign in with Microsoft, which Inbie doesn't support yet.")
)

// loginCheckTimeout limits the login check, so a server that stops answering does not
// hold AddAccount.
const loginCheckTimeout = time.Minute

// AccountStore keeps the accounts.
type AccountStore interface {
	CreateAccount(ctx context.Context, account domain.Account) (domain.AccountID, error)
	GetAccountByID(ctx context.Context, id domain.AccountID) (domain.Account, error)
	ListAccounts(ctx context.Context) ([]domain.Account, error)
	UpdateAccountSignature(ctx context.Context, id domain.AccountID, signature string) error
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

// ServerFinder finds the mail servers of an address.
type ServerFinder interface {
	FindServers(ctx context.Context, email string) (domain.MailServers, error)
}

// SyncService syncs the accounts' mail.
type SyncService interface {
	// AccountsChanged starts the sync of added accounts and stops that of removed ones.
	AccountsChanged()
	// AccountStatus is how the account's sync goes.
	AccountStatus(id domain.AccountID) domain.AccountStatus
	// RestartAccount connects the account's sync again now, with the password the
	// keychain holds.
	RestartAccount(id domain.AccountID)
}

// Service adds, lists and removes the IMAP accounts, and finds their servers.
type Service struct {
	accountStore AccountStore
	keychain     Keychain
	imapDialer   IMAPDialer
	smtpDialer   SMTPDialer
	serverFinder ServerFinder
	syncService  SyncService
	now          func() time.Time
	loginTimeout time.Duration
}

// New creates the account service.
func New(
	accountStore AccountStore,
	keychain Keychain,
	imapDialer IMAPDialer,
	smtpDialer SMTPDialer,
	serverFinder ServerFinder,
	syncService SyncService,
) *Service {
	return &Service{
		accountStore: accountStore,
		keychain:     keychain,
		imapDialer:   imapDialer,
		smtpDialer:   smtpDialer,
		serverFinder: serverFinder,
		syncService:  syncService,
		now:          time.Now,
		loginTimeout: loginCheckTimeout,
	}
}
