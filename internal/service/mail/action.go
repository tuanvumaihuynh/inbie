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
	domain.MailboxRoleJunk,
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

// MoveParams moves threads to a mailbox of their account.
type MoveParams struct {
	ThreadIDs []domain.ThreadID
	MailboxID domain.MailboxID
}

// Move moves the threads' messages that their list shows to a mailbox, and returns the
// move that Undo takes back. Mail the person sent or drafted stays. On Gmail, moving to
// a label adds the label and takes the messages out of the inbox.
func (s *Service) Move(ctx context.Context, params MoveParams) (domain.Move, error) {
	change, err := s.messageStore.MoveThreads(ctx, params.ThreadIDs, params.MailboxID)
	if err != nil {
		return nil, writeError("move threads", err)
	}

	s.applied(change)

	return change.Move, nil
}

// SetJunkParams marks threads junk or not junk.
type SetJunkParams struct {
	ThreadIDs []domain.ThreadID
	Junk      bool
}

// SetJunk moves the threads' messages to the junk mailbox, or their messages in the junk
// mailbox back to the inbox, and returns the move that Undo takes back.
func (s *Service) SetJunk(ctx context.Context, params SetJunkParams) (domain.Move, error) {
	change, err := s.messageStore.SetThreadsJunk(ctx, params.ThreadIDs, params.Junk)
	if err != nil {
		return nil, writeError("set threads junk", err)
	}

	s.applied(change)

	return change.Move, nil
}

// Undo puts the messages of an archive, a delete, a move or a junk change back where
// they were. A message that is gone since is skipped.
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
	case errors.Is(err, domain.ErrNoJunkMailbox):
		return ErrNoJunkMailbox
	case errors.Is(err, domain.ErrNoInboxMailbox):
		return ErrNoInboxMailbox
	case errors.Is(err, domain.ErrMailboxNotFound):
		return ErrMailboxNotFound
	case errors.Is(err, domain.ErrMailboxOfOtherAccount):
		return ErrOtherAccount
	default:
		return fmt.Errorf("%s: %w", operation, err)
	}
}
