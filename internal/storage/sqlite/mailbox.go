package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqltype"
)

// MailboxStore keeps the IMAP folders of each account and how far they are synced.
type MailboxStore struct {
	db      *DB
	queries gen.Queries
}

// NewMailboxStore creates a MailboxStore on db.
func NewMailboxStore(db *DB, queries gen.Queries) *MailboxStore {
	return &MailboxStore{db: db, queries: queries}
}

// CreateMailbox stores mailbox and returns its new ID; mailbox.ID is ignored. It returns
// domain.ErrMailboxExists when its account already has a mailbox at its path, and
// domain.ErrAccountNotFound when the account is gone.
func (s *MailboxStore) CreateMailbox(ctx context.Context, mailbox domain.Mailbox) (domain.MailboxID, error) {
	id, err := s.queries.MailboxCreate(ctx, s.db.writer, gen.MailboxCreateParams{
		AccountID:       int64(mailbox.AccountID),
		Path:            mailbox.Path,
		Delimiter:       mailbox.Delimiter,
		Role:            (*string)(mailbox.Role),
		UidValidity:     mailbox.UIDValidity,
		UidNext:         mailbox.UIDNext,
		HighestModseq:   mailbox.HighestModSeq,
		OldestSyncedUid: mailbox.OldestSyncedUID,
		SyncedAt:        (*sqltype.Time)(mailbox.SyncedAt),
	})
	if err != nil {
		if isUniqueError(err, "mailboxes.account_id, mailboxes.path") {
			return 0, domain.ErrMailboxExists
		}

		if isForeignKeyError(err) {
			return 0, domain.ErrAccountNotFound
		}

		return 0, fmt.Errorf("create mailbox: %w", err)
	}

	return domain.MailboxID(id), nil
}

// ListMailboxesByAccount returns the mailboxes of the account with accountID, by path.
func (s *MailboxStore) ListMailboxesByAccount(ctx context.Context, accountID domain.AccountID) ([]domain.Mailbox, error) {
	rows, err := s.queries.MailboxListByAccount(ctx, s.db.reader, int64(accountID))
	if err != nil {
		return nil, fmt.Errorf("list mailboxes: %w", err)
	}

	mailboxes := make([]domain.Mailbox, len(rows))
	for i, row := range rows {
		mailboxes[i] = mailboxFromRow(row)
	}

	return mailboxes, nil
}

// GetMailboxByID returns the mailbox with id, or domain.ErrMailboxNotFound.
func (s *MailboxStore) GetMailboxByID(ctx context.Context, id domain.MailboxID) (domain.Mailbox, error) {
	row, err := s.queries.MailboxGetByID(ctx, s.db.reader, int64(id))
	if err != nil {
		if isNoRowsError(err) {
			return domain.Mailbox{}, domain.ErrMailboxNotFound
		}

		return domain.Mailbox{}, fmt.Errorf("get mailbox by id: %w", err)
	}

	return mailboxFromRow(row), nil
}

// sidebarRoleOrder puts the mailboxes with a role in the order a sidebar lists them,
// before the folders.
var sidebarRoleOrder = map[domain.MailboxRole]int{
	domain.MailboxRoleInbox:   0,
	domain.MailboxRoleDrafts:  1,
	domain.MailboxRoleSent:    2,
	domain.MailboxRoleArchive: 3,
	domain.MailboxRoleAll:     4,
	domain.MailboxRoleJunk:    5,
	domain.MailboxRoleTrash:   6,
}

func sidebarRank(mb domain.Mailbox) int {
	if mb.Role == nil {
		return len(sidebarRoleOrder)
	}

	return sidebarRoleOrder[*mb.Role]
}

// ListMailboxSummaries returns every account's mailboxes in sidebar order, by account,
// the mailboxes with a role first, then the folders by path, each with the closest
// mailbox above it and its thread counts. A count leaves out mail in the trash or the
// junk mailbox, except in those mailboxes.
func (s *MailboxStore) ListMailboxSummaries(ctx context.Context) ([]domain.MailboxSummary, error) {
	var summaries []domain.MailboxSummary
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		rows, err := s.queries.MailboxList(ctx, tx)
		if err != nil {
			return fmt.Errorf("list mailboxes: %w", err)
		}

		counts, err := s.queries.MailboxListThreadCounts(ctx, tx)
		if err != nil {
			return fmt.Errorf("list mailbox thread counts: %w", err)
		}

		byMailbox := make(map[int64]gen.MailboxListThreadCountsRow, len(counts))
		for _, c := range counts {
			byMailbox[c.MailboxID] = c
		}

		mailboxes := make([]domain.Mailbox, len(rows))
		for i, row := range rows {
			mailboxes[i] = mailboxFromRow(row)
		}

		summaries = make([]domain.MailboxSummary, len(mailboxes))
		for i, mb := range mailboxes {
			c := byMailbox[int64(mb.ID)]
			summaries[i] = domain.MailboxSummary{Mailbox: mb, Threads: int(c.Threads), Unread: int(c.Unread)}

			var parent *domain.Mailbox
			for j, other := range mailboxes {
				if other.IsAbove(mb) && (parent == nil || len(other.Path) > len(parent.Path)) {
					parent = &mailboxes[j]
				}
			}

			if parent != nil {
				summaries[i].ParentID = &parent.ID
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(summaries, func(x, y domain.MailboxSummary) int {
		return cmp.Or(
			cmp.Compare(x.Mailbox.AccountID, y.Mailbox.AccountID),
			cmp.Compare(sidebarRank(x.Mailbox), sidebarRank(y.Mailbox)),
			cmp.Compare(x.Mailbox.Path, y.Mailbox.Path),
		)
	})

	return summaries, nil
}

// UpdateMailbox replaces the delimiter, role and sync state of mailbox, or returns
// domain.ErrMailboxNotFound.
func (s *MailboxStore) UpdateMailbox(ctx context.Context, mailbox domain.Mailbox) error {
	n, err := s.queries.MailboxUpdate(ctx, s.db.writer, mailboxUpdateParams(mailbox))
	if err != nil {
		return fmt.Errorf("update mailbox: %w", err)
	}

	if n == 0 {
		return domain.ErrMailboxNotFound
	}

	return nil
}

// DeleteMailbox deletes the mailbox with id and its locations, or returns
// domain.ErrMailboxNotFound. The messages stay.
func (s *MailboxStore) DeleteMailbox(ctx context.Context, id domain.MailboxID) error {
	n, err := s.queries.MailboxDelete(ctx, s.db.writer, int64(id))
	if err != nil {
		return fmt.Errorf("delete mailbox: %w", err)
	}

	if n == 0 {
		return domain.ErrMailboxNotFound
	}

	return nil
}

// ResetMailbox forgets every message the mailbox holds and saves mailbox's new sync
// state, as when its UIDVALIDITY changes. Drafts still waiting for a server copy stay
// listed. It returns domain.ErrMailboxNotFound when the mailbox is gone. The messages
// stay; DeleteMessagesWithoutLocation removes those left nowhere.
func (s *MailboxStore) ResetMailbox(ctx context.Context, mailbox domain.Mailbox) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		params := gen.LocationDeleteByMailboxParams{MailboxID: int64(mailbox.ID), DraftPlaceholderMax: domain.DraftPlaceholderMax}
		if err := s.queries.LocationDeleteByMailbox(ctx, tx, params); err != nil {
			return fmt.Errorf("delete locations: %w", err)
		}

		n, err := s.queries.MailboxUpdate(ctx, tx, mailboxUpdateParams(mailbox))
		if err != nil {
			return fmt.Errorf("update mailbox: %w", err)
		}

		if n == 0 {
			return domain.ErrMailboxNotFound
		}

		return nil
	})
}
