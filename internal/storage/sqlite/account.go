package sqlite

import (
	"context"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqltype"
)

// AccountStore keeps the IMAP accounts.
type AccountStore struct {
	db      *DB
	queries gen.Queries
}

// NewAccountStore creates an AccountStore on db.
func NewAccountStore(db *DB, queries gen.Queries) *AccountStore {
	return &AccountStore{db: db, queries: queries}
}

// CreateAccount stores account and returns its new ID; account.ID is ignored. It returns
// domain.ErrAccountExists when an account already has its email.
func (s *AccountStore) CreateAccount(ctx context.Context, account domain.Account) (domain.AccountID, error) {
	id, err := s.queries.AccountCreate(ctx, s.db.writer, gen.AccountCreateParams{
		Email:        account.Email,
		ImapHost:     account.IMAPHost,
		ImapPort:     int64(account.IMAPPort),
		ImapSecurity: string(account.IMAPSecurity),
		Username:     account.Username,
		CreatedAt:    sqltype.Time(account.CreatedAt),
		SmtpHost:     account.SMTPHost,
		SmtpPort:     int64(account.SMTPPort),
		SmtpSecurity: string(account.SMTPSecurity),
	})
	if err != nil {
		if isUniqueError(err, "accounts.email") {
			return 0, domain.ErrAccountExists
		}

		return 0, fmt.Errorf("create account: %w", err)
	}

	return domain.AccountID(id), nil
}

// GetAccountByID returns the account with id, or domain.ErrAccountNotFound.
func (s *AccountStore) GetAccountByID(ctx context.Context, id domain.AccountID) (domain.Account, error) {
	row, err := s.queries.AccountGetByID(ctx, s.db.reader, int64(id))
	if err != nil {
		if isNoRowsError(err) {
			return domain.Account{}, domain.ErrAccountNotFound
		}

		return domain.Account{}, fmt.Errorf("get account by id: %w", err)
	}

	return accountFromRow(row), nil
}

// ListAccounts returns every account, by email.
func (s *AccountStore) ListAccounts(ctx context.Context) ([]domain.Account, error) {
	rows, err := s.queries.AccountList(ctx, s.db.reader)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	accounts := make([]domain.Account, len(rows))
	for i, row := range rows {
		accounts[i] = accountFromRow(row)
	}

	return accounts, nil
}

// UpdateAccountSignature replaces the signature of the account with id, or returns
// domain.ErrAccountNotFound.
func (s *AccountStore) UpdateAccountSignature(ctx context.Context, id domain.AccountID, signature string) error {
	n, err := s.queries.AccountUpdateSignature(ctx, s.db.writer, gen.AccountUpdateSignatureParams{
		ID:        int64(id),
		Signature: signature,
	})
	if err != nil {
		return fmt.Errorf("update account signature: %w", err)
	}

	if n == 0 {
		return domain.ErrAccountNotFound
	}

	return nil
}

// DeleteAccount deletes the account with id and all of its mail, or returns
// domain.ErrAccountNotFound.
func (s *AccountStore) DeleteAccount(ctx context.Context, id domain.AccountID) error {
	n, err := s.queries.AccountDelete(ctx, s.db.writer, int64(id))
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
	}

	if n == 0 {
		return domain.ErrAccountNotFound
	}

	return nil
}
