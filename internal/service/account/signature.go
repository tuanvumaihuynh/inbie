package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// UpdateAccountSignatureParams is the signature to give an account.
type UpdateAccountSignatureParams struct {
	ID        domain.AccountID
	Signature string
}

// UpdateAccountSignature replaces an account's signature and returns the account.
func (s *Service) UpdateAccountSignature(ctx context.Context, params UpdateAccountSignatureParams) (AccountWithStatus, error) {
	if err := s.accountStore.UpdateAccountSignature(ctx, params.ID, params.Signature); err != nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			return AccountWithStatus{}, ErrAccountNotFound
		}

		return AccountWithStatus{}, fmt.Errorf("update account signature: %w", err)
	}

	account, err := s.accountStore.GetAccountByID(ctx, params.ID)
	if err != nil {
		if errors.Is(err, domain.ErrAccountNotFound) {
			return AccountWithStatus{}, ErrAccountNotFound
		}

		return AccountWithStatus{}, fmt.Errorf("get account: %w", err)
	}

	return AccountWithStatus{Account: account, Status: s.syncService.AccountStatus(account.ID)}, nil
}
