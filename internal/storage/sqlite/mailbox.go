package sqlite

import (
	"context"
	"database/sql"
	"fmt"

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

// UpdateMailbox replaces the role and sync state of mailbox, or returns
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
// state, as when its UIDVALIDITY changes. It returns domain.ErrMailboxNotFound when the
// mailbox is gone. The messages stay; DeleteMessagesWithoutLocation removes those left
// nowhere.
func (s *MailboxStore) ResetMailbox(ctx context.Context, mailbox domain.Mailbox) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := s.queries.LocationDeleteByMailbox(ctx, tx, int64(mailbox.ID)); err != nil {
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
