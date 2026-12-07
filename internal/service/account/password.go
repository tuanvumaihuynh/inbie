package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// UpdateAccountPasswordParams is the new password of an account.
type UpdateAccountPasswordParams struct {
	ID       domain.AccountID
	Password string
}

// UpdateAccountPassword logs in to the account's IMAP and SMTP servers with the new
// password, saves it only when both take it, and connects the account's sync again.
func (s *Service) UpdateAccountPassword(ctx context.Context, params UpdateAccountPasswordParams) (AccountWithStatus, error) {
	if params.Password == "" {
		return AccountWithStatus{}, apperr.Invalid("password is required")
	}

	account, err := s.accountStore.GetAccountByID(ctx, params.ID)
	if err != nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			return AccountWithStatus{}, ErrAccountNotFound
		}

		return AccountWithStatus{}, fmt.Errorf("get account: %w", err)
	}

	if err := s.checkLogin(ctx, account, params.Password); err != nil {
		return AccountWithStatus{}, err
	}

	if err := s.keychain.WritePassword(KeychainAccount(account.ID), params.Password); err != nil {
		return AccountWithStatus{}, fmt.Errorf("%w: %w", ErrPasswordNotUpdated, err)
	}

	s.syncService.RestartAccount(account.ID)

	return AccountWithStatus{Account: account, Status: s.syncService.AccountStatus(account.ID)}, nil
}
