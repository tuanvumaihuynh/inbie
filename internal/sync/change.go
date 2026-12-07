package sync

import (
	"context"
	"fmt"
	"log/slog"

	goimap "github.com/emersion/go-imap/v2"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
)

// maxChangePasses limits how often one round goes through the pending changes. A
// change that waits for a move of the same message runs in the pass after it.
const maxChangePasses = 4

var changeFlags = map[domain.ChangeKind]goimap.Flag{
	domain.ChangeKindSeen:     goimap.FlagSeen,
	domain.ChangeKindFlagged:  goimap.FlagFlagged,
	domain.ChangeKindAnswered: goimap.FlagAnswered,
}

// gmailInboxLabel is the Gmail label of the inbox.
const gmailInboxLabel = `\Inbox`

// runPendingChanges sends the account's local writes to the server, oldest first. A
// change the server took is deleted; one it refused is undone locally and dropped. A
// lost connection ends the round, and the change stays for the next one.
func (a *accountSync) runPendingChanges(ctx context.Context, client IMAPClient) error {
	for range maxChangePasses {
		changes, err := a.s.messageStore.ListPendingChanges(ctx, a.account.ID)
		if err != nil {
			return fmt.Errorf("list pending changes: %w", err)
		}

		if len(changes) == 0 {
			return nil
		}

		stored, err := a.s.mailboxStore.ListMailboxesByAccount(ctx, a.account.ID)
		if err != nil {
			return fmt.Errorf("list mailboxes: %w", err)
		}

		mailboxes := make(map[domain.MailboxID]domain.Mailbox, len(stored))
		for _, mb := range stored {
			mailboxes[mb.ID] = mb
		}

		progress := false
		for _, change := range changes {
			ran, err := a.runChange(ctx, client, mailboxes, change)
			if err != nil {
				return err
			}

			progress = progress || ran
		}

		if !progress {
			return nil
		}
	}

	return nil
}

// runChange sends one change and reports whether it is done with it. A change of a
// message that waits for a move is left for a later pass.
func (a *accountSync) runChange(ctx context.Context, client IMAPClient, mailboxes map[domain.MailboxID]domain.Mailbox, change domain.PendingChange) (bool, error) {
	if change.Kind == domain.ChangeKindMove {
		return a.runMove(ctx, client, mailboxes, change)
	}

	locations, err := a.s.messageStore.ListMessageLocations(ctx, change.MessageID)
	if err != nil {
		return false, fmt.Errorf("list message locations: %w", err)
	}

	var (
		target  *domain.Location
		waiting bool
	)
	for _, l := range locations {
		mb, ok := mailboxes[l.MailboxID]
		switch {
		case !ok:
		case l.UID < 0:
			waiting = true
		case (change.Kind == domain.ChangeKindInbox || change.Kind == domain.ChangeKindLabel) && mb.Role != nil &&
			(*mb.Role == domain.MailboxRoleTrash || *mb.Role == domain.MailboxRoleJunk):
			// Gmail labels mail in the trash or spam only once it is out of it.
		case target == nil:
			target = &l
		}
	}

	label, labelOK := mailboxes[change.To]
	if target == nil && waiting && (change.Kind != domain.ChangeKindLabel || labelOK) {
		return false, nil
	}

	if target == nil || (change.Kind == domain.ChangeKindLabel && !labelOK) {
		if err := a.s.messageStore.DropPendingChange(ctx, change); err != nil {
			return false, fmt.Errorf("drop pending change: %w", err)
		}

		return true, nil
	}

	err = client.SelectMailbox(ctx, mailboxes[target.MailboxID].Path)
	if err == nil {
		uids := []uint32{uidFromInt(target.UID)}
		switch change.Kind {
		case domain.ChangeKindInbox:
			err = client.StoreGmailLabel(ctx, imap.StoreGmailLabelParams{UIDs: uids, Label: gmailInboxLabel, Value: change.Value})
		case domain.ChangeKindLabel:
			err = client.StoreGmailLabel(ctx, imap.StoreGmailLabelParams{UIDs: uids, Label: label.Path, Value: change.Value})
		default:
			err = client.StoreFlag(ctx, imap.StoreFlagParams{UIDs: uids, Flag: changeFlags[change.Kind], Value: change.Value})
		}
	}

	if err != nil {
		return a.refuseChange(ctx, change, err)
	}

	if _, err := a.s.messageStore.CompletePendingChange(ctx, change, domain.ChangeResult{}); err != nil {
		return false, fmt.Errorf("complete pending change: %w", err)
	}

	return true, nil
}

// runMove moves a message on the server. A target folder the core added, such as
// Archive, is created first; a server that has it refuses, which is fine.
func (a *accountSync) runMove(ctx context.Context, client IMAPClient, mailboxes map[domain.MailboxID]domain.Mailbox, change domain.PendingChange) (bool, error) {
	var result domain.ChangeResult
	if change.From.MailboxID != change.To {
		from, fromOK := mailboxes[change.From.MailboxID]
		to, toOK := mailboxes[change.To]
		if !fromOK || !toOK {
			if err := a.s.messageStore.DropPendingChange(ctx, change); err != nil {
				return false, fmt.Errorf("drop pending change: %w", err)
			}

			return true, nil
		}

		if to.UIDValidity == 0 {
			if err := client.CreateMailbox(ctx, to.Path); err != nil && !imap.IsRefused(err) {
				return false, err
			}
		}

		uid := uidFromInt(change.From.UID)
		moved, err := func() (imap.MoveResult, error) {
			if err := client.SelectMailbox(ctx, from.Path); err != nil {
				return imap.MoveResult{}, err
			}

			return client.MoveMessages(ctx, []uint32{uid}, to.Path)
		}()
		if err != nil {
			return a.refuseChange(ctx, change, err)
		}

		if newUID, ok := moved.UIDs[uid]; ok && (to.UIDValidity == 0 || int64(moved.UIDValidity) == to.UIDValidity) {
			result.MovedTo = &domain.Location{MailboxID: to.ID, UID: int64(newUID), MessageID: change.MessageID}
		}
	}

	completed, err := a.s.messageStore.CompletePendingChange(ctx, change, result)
	if err != nil {
		return false, fmt.Errorf("complete pending change: %w", err)
	}

	a.orphans = a.orphans || completed.Orphans
	a.s.publishThreads(completed.Threads)

	return true, nil
}

// refuseChange undoes a change the server refused. Any other error is a lost
// connection, which ends the round.
func (a *accountSync) refuseChange(ctx context.Context, change domain.PendingChange, err error) (bool, error) {
	if !imap.IsRefused(err) {
		return false, err
	}

	a.logger.WarnContext(ctx, "server refused a change, undoing it",
		slog.String("kind", string(change.Kind)),
		slog.Int64("message_id", int64(change.MessageID)),
		slog.Any("error", err),
	)

	threads, err := a.s.messageStore.RevertPendingChange(ctx, change)
	if err != nil {
		return false, fmt.Errorf("revert pending change: %w", err)
	}

	a.s.publishThreads(threads)

	return true, nil
}
