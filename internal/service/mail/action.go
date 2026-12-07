package mail

import (
	"context"
	"errors"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// UnreadCounts counts the threads with unread mail in each view of the sidebar.
type UnreadCounts struct {
	AllInboxes int
	Flagged    int
	Mailboxes  map[domain.MailboxRole]int
	// Spaces counts the inbox mail of each Space, by ID.
	Spaces map[string]int
}

// countedRoles are the mailbox roles GetUnreadCounts counts.
var countedRoles = []domain.MailboxRole{
	domain.MailboxRoleInbox,
	domain.MailboxRoleSent,
	domain.MailboxRoleDrafts,
	domain.MailboxRoleArchive,
	domain.MailboxRoleTrash,
	domain.MailboxRoleAll,
}

// GetUnreadCounts returns how many threads with unread mail each view holds, as
// ListThreads with Unread set lists them.
func (s *Service) GetUnreadCounts(ctx context.Context) (UnreadCounts, error) {
	counts := UnreadCounts{Mailboxes: map[domain.MailboxRole]int{}, Spaces: map[string]int{}}
	for _, role := range countedRoles {
		n, err := s.searchStore.CountUnreadThreads(ctx, domain.SearchFilter{Role: &role})
		if err != nil {
			return UnreadCounts{}, fmt.Errorf("count unread %s threads: %w", role, err)
		}

		counts.Mailboxes[role] = n
	}

	counts.AllInboxes = counts.Mailboxes[domain.MailboxRoleInbox]

	n, err := s.searchStore.CountUnreadThreads(ctx, domain.SearchFilter{Flagged: true})
	if err != nil {
		return UnreadCounts{}, fmt.Errorf("count unread flagged threads: %w", err)
	}

	counts.Flagged = n

	cfg, _ := s.configService.Current()
	for id := range cfg.Spaces {
		spaceFilter, _ := cfg.SpaceFilter(id)
		n, err := s.searchStore.CountUnreadThreads(ctx, domain.SearchFilter{Role: new(domain.MailboxRoleInbox), DeliveredTo: &spaceFilter})
		if err != nil {
			return UnreadCounts{}, fmt.Errorf("count unread threads of space %s: %w", id, err)
		}

		counts.Spaces[id] = n
	}

	return counts, nil
}

// SetSeenParams marks threads read or unread.
type SetSeenParams struct {
	ThreadIDs []domain.ThreadID
	Seen      bool
}

// SetSeen marks threads read, every message of each, or unread, the newest received
// message of each. The change shows at once and reaches the servers in the background.
func (s *Service) SetSeen(ctx context.Context, params SetSeenParams) error {
	change, err := s.messageStore.SetThreadsSeen(ctx, params.ThreadIDs, params.Seen)
	if err != nil {
		return writeError("set threads seen", err)
	}

	s.applied(change)

	return nil
}

// SetFlaggedParams flags or unflags threads.
type SetFlaggedParams struct {
	ThreadIDs []domain.ThreadID
	Flagged   bool
}

// SetFlagged flags the newest received message of each thread, or unflags every
// message of each.
func (s *Service) SetFlagged(ctx context.Context, params SetFlaggedParams) error {
	change, err := s.messageStore.SetThreadsFlagged(ctx, params.ThreadIDs, params.Flagged)
	if err != nil {
		return writeError("set threads flagged", err)
	}

	s.applied(change)

	return nil
}

// Archive takes the threads' messages out of the inbox, and returns the move that
// Undo takes back.
func (s *Service) Archive(ctx context.Context, threadIDs []domain.ThreadID) (domain.Move, error) {
	change, err := s.messageStore.ArchiveThreads(ctx, threadIDs)
	if err != nil {
		return nil, writeError("archive threads", err)
	}

	s.applied(change)

	return change.Move, nil
}

// Delete moves the threads' messages outside the trash to the trash, and returns the
// move that Undo takes back.
func (s *Service) Delete(ctx context.Context, threadIDs []domain.ThreadID) (domain.Move, error) {
	change, err := s.messageStore.DeleteThreads(ctx, threadIDs)
	if err != nil {
		return nil, writeError("delete threads", err)
	}

	s.applied(change)

	return change.Move, nil
}

// Undo puts the messages of an archive or a delete back where they were. A message
// that is gone since is skipped.
func (s *Service) Undo(ctx context.Context, move domain.Move) error {
	change, err := s.messageStore.UndoMove(ctx, move)
	if err != nil {
		return writeError("undo move", err)
	}

	s.applied(change)

	return nil
}

// applied shows a local write: the app reloads its threads, and each account's sync
// sends it to the server.
func (s *Service) applied(change domain.LocalChange) {
	s.syncService.PublishThreads(change.Threads)
	s.syncService.ChangesQueued(change.Accounts)
}

func writeError(operation string, err error) error {
	switch {
	case errors.Is(err, domain.ErrThreadNotFound):
		return ErrThreadNotFound
	case errors.Is(err, domain.ErrNoTrashMailbox):
		return ErrNoTrashMailbox
	default:
		return fmt.Errorf("%s: %w", operation, err)
	}
}
