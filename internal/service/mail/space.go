package mail

import (
	"context"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// The number of addresses ListReceivedAddresses returns. A larger limit is cut to
// maxReceivedAddresses.
const (
	defaultReceivedAddresses = 50
	maxReceivedAddresses     = 200
)

// ReceivedAddress is an address mail was received at, and the Space that holds that mail.
type ReceivedAddress struct {
	domain.ReceivedAddress
	// SpaceID is empty when no Space covers the address.
	SpaceID string
}

// ListReceivedAddresses returns up to limit addresses mail was received at, the one with
// the most mail first, each with the Space that holds its mail. A limit of 0 takes the
// default.
func (s *Service) ListReceivedAddresses(ctx context.Context, limit int) ([]ReceivedAddress, error) {
	switch {
	case limit < 0:
		return nil, ErrInvalidLimit
	case limit == 0:
		limit = defaultReceivedAddresses
	default:
		limit = min(limit, maxReceivedAddresses)
	}

	addresses, err := s.messageStore.ListReceivedAddresses(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list received addresses: %w", err)
	}

	cfg, _ := s.configService.Current()
	res := make([]ReceivedAddress, len(addresses))
	for i, a := range addresses {
		res[i].ReceivedAddress = a
		res[i].SpaceID, _ = cfg.SpaceOf(a.Email)
	}

	return res, nil
}
