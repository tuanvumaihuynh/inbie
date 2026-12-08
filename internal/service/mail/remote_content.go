package mail

import (
	"context"
	"errors"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// The errors of remote content.
var (
	ErrInvalidTrustedSender  = apperr.Invalid("a trusted sender is an email address or a domain such as example.com")
	ErrTrustedSenderNotFound = apperr.NotFound("the sender is not trusted")
)

// AllowRemoteContent keeps that the message with id loads its remote content, in Spam
// too. An unknown message fails with ErrMessageNotFound.
func (s *Service) AllowRemoteContent(ctx context.Context, id domain.MessageID) error {
	if err := s.remoteContentStore.AllowRemoteContent(ctx, id, s.now()); err != nil {
		if errors.Is(err, domain.ErrMessageNotFound) {
			return ErrMessageNotFound
		}

		return fmt.Errorf("allow remote content: %w", err)
	}

	return nil
}

// TrustSender trusts an address, or a domain with its subdomains, so its mail loads
// remote content. It returns the sender as kept: lowercase, a domain without an @.
func (s *Service) TrustSender(ctx context.Context, sender string) (domain.TrustedSender, error) {
	normalized, ok := domain.NormalizeTrustedSender(sender)
	if !ok {
		return domain.TrustedSender{}, ErrInvalidTrustedSender
	}

	trusted := domain.TrustedSender{Sender: normalized, TrustedAt: s.now()}
	if err := s.remoteContentStore.TrustSender(ctx, trusted); err != nil {
		return domain.TrustedSender{}, fmt.Errorf("trust sender: %w", err)
	}

	return trusted, nil
}

// ListTrustedSenders returns the trusted addresses and domains, sorted.
func (s *Service) ListTrustedSenders(ctx context.Context) ([]domain.TrustedSender, error) {
	senders, err := s.remoteContentStore.ListTrustedSenders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list trusted senders: %w", err)
	}

	return senders, nil
}

// RemoveTrustedSender stops trusting an address or a domain. One that is not trusted
// fails with ErrTrustedSenderNotFound.
func (s *Service) RemoveTrustedSender(ctx context.Context, sender string) error {
	normalized, ok := domain.NormalizeTrustedSender(sender)
	if !ok {
		return ErrInvalidTrustedSender
	}

	if err := s.remoteContentStore.DeleteTrustedSender(ctx, normalized); err != nil {
		if errors.Is(err, domain.ErrTrustedSenderNotFound) {
			return ErrTrustedSenderNotFound
		}

		return fmt.Errorf("delete trusted sender: %w", err)
	}

	return nil
}
