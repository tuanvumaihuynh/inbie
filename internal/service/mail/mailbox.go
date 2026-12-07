package mail

import (
	"context"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// ListMailboxes returns every account's mailboxes in sidebar order: by account, the
// mailboxes with a role first, then the folders and Gmail labels by path. Each counts
// the threads its view lists, and those with unread mail there.
func (s *Service) ListMailboxes(ctx context.Context) ([]domain.MailboxSummary, error) {
	mailboxes, err := s.mailboxStore.ListMailboxSummaries(ctx)
	if err != nil {
		return nil, fmt.Errorf("list mailbox summaries: %w", err)
	}

	return mailboxes, nil
}
