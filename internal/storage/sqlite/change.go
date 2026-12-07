package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

// archiveMailboxPath is the folder Archive creates on a server with no archive mailbox.
const archiveMailboxPath = "Archive"

// writeMessage is a message of a thread a local write changes.
type writeMessage struct {
	id         domain.MessageID
	accountID  domain.AccountID
	threadID   domain.ThreadID
	flags      domain.MessageFlags
	labelRoles []domain.MailboxRole
	// gmailLabels are the label mailboxes of the message's Gmail labels.
	gmailLabels []domain.MailboxID
	roles       domain.MessageRoles
	locations   []domain.Location
}

// writeAccount is the state of an account a local write needs: its mailboxes, and
// whether it is a Gmail account, which keeps an All Mail mailbox.
type writeAccount struct {
	mailboxes map[domain.MailboxID]domain.Mailbox
	gmail     bool
}

func (a writeAccount) mailboxWithRole(role domain.MailboxRole) (domain.Mailbox, bool) {
	var found []domain.Mailbox
	for _, mb := range a.mailboxes {
		if mb.Role != nil && *mb.Role == role {
			found = append(found, mb)
		}
	}

	if len(found) == 0 {
		return domain.Mailbox{}, false
	}

	return slices.MinFunc(found, func(x, y domain.Mailbox) int { return int(x.ID - y.ID) }), true
}

func (a writeAccount) role(id domain.MailboxID) *domain.MailboxRole {
	return a.mailboxes[id].Role
}

// localWrite collects what a write changed inside its transaction.
type localWrite struct {
	s        *MessageStore
	tx       *sql.Tx
	accounts map[domain.AccountID]*writeAccount
	threads  threadSet
	pending  map[domain.AccountID]bool
	move     domain.Move
}

func (s *MessageStore) newLocalWrite(tx *sql.Tx) *localWrite {
	return &localWrite{
		s:        s,
		tx:       tx,
		accounts: map[domain.AccountID]*writeAccount{},
		threads:  threadSet{},
		pending:  map[domain.AccountID]bool{},
	}
}

func (w *localWrite) result() domain.LocalChange {
	change := domain.LocalChange{Threads: w.threads.list(), Move: w.move}
	for id := range w.pending {
		change.Accounts = append(change.Accounts, id)
	}

	slices.Sort(change.Accounts)

	return change
}

func (w *localWrite) account(ctx context.Context, id domain.AccountID) (*writeAccount, error) {
	if a, ok := w.accounts[id]; ok {
		return a, nil
	}

	rows, err := w.s.queries.MailboxListByAccount(ctx, w.tx, int64(id))
	if err != nil {
		return nil, fmt.Errorf("list mailboxes: %w", err)
	}

	a := &writeAccount{mailboxes: map[domain.MailboxID]domain.Mailbox{}}
	for _, row := range rows {
		mb := mailboxFromRow(row)
		a.mailboxes[mb.ID] = mb
		a.gmail = a.gmail || (mb.Role != nil && *mb.Role == domain.MailboxRoleAll)
	}

	w.accounts[id] = a

	return a, nil
}

// thread returns the messages of the thread with id, oldest first, or
// domain.ErrThreadNotFound.
func (w *localWrite) thread(ctx context.Context, id domain.ThreadID) ([]*writeMessage, error) {
	if _, err := w.s.queries.ThreadGetByID(ctx, w.tx, int64(id)); err != nil {
		if isNoRowsError(err) {
			return nil, domain.ErrThreadNotFound
		}

		return nil, fmt.Errorf("get thread by id: %w", err)
	}

	rows, err := w.s.queries.MessageListByThread(ctx, w.tx, int64(id))
	if err != nil {
		return nil, fmt.Errorf("list messages by thread: %w", err)
	}

	labelRoles, err := w.s.queries.MessageLabelRoleListByThread(ctx, w.tx, int64(id))
	if err != nil {
		return nil, fmt.Errorf("list label roles by thread: %w", err)
	}

	locations, err := w.s.queries.LocationListByThread(ctx, w.tx, int64(id))
	if err != nil {
		return nil, fmt.Errorf("list locations by thread: %w", err)
	}

	gmailLabels, err := w.s.queries.MessageGmailLabelListByThread(ctx, w.tx, int64(id))
	if err != nil {
		return nil, fmt.Errorf("list gmail labels by thread: %w", err)
	}

	byID := map[domain.MessageID]*writeMessage{}
	messages := make([]*writeMessage, 0, len(rows))
	for _, row := range rows {
		m := &writeMessage{
			id:        domain.MessageID(row.Rowid),
			accountID: domain.AccountID(row.AccountID),
			threadID:  domain.ThreadID(row.ThreadID),
			flags:     domain.MessageFlags{Seen: row.Seen, Flagged: row.Flagged, Answered: row.Answered},
		}
		byID[m.id] = m
		messages = append(messages, m)
	}

	for _, r := range labelRoles {
		if m, ok := byID[domain.MessageID(r.MessageRowid)]; ok {
			m.labelRoles = append(m.labelRoles, domain.MailboxRole(r.Role))
		}
	}

	for _, l := range locations {
		if m, ok := byID[domain.MessageID(l.MessageRowid)]; ok {
			m.locations = append(m.locations, domain.Location{
				MailboxID: domain.MailboxID(l.MailboxID),
				UID:       l.Uid,
				MessageID: m.id,
			})
		}
	}

	for _, g := range gmailLabels {
		if m, ok := byID[domain.MessageID(g.MessageRowid)]; ok {
			m.gmailLabels = append(m.gmailLabels, domain.MailboxID(g.MailboxID))
		}
	}

	for _, m := range messages {
		if err := w.setRoles(ctx, m); err != nil {
			return nil, err
		}
	}

	return messages, nil
}

func (w *localWrite) setRoles(ctx context.Context, m *writeMessage) error {
	a, err := w.account(ctx, m.accountID)
	if err != nil {
		return err
	}

	m.roles = append(domain.MessageRoles{}, m.labelRoles...)
	for _, l := range m.locations {
		if role := a.role(l.MailboxID); role != nil {
			m.roles = append(m.roles, *role)
		}
	}

	return nil
}

// setFlag gives the message's flag of kind value, and records the change for the
// server.
func (w *localWrite) setFlag(ctx context.Context, m *writeMessage, kind domain.ChangeKind, value bool) error {
	flags := m.flags
	switch kind {
	case domain.ChangeKindSeen:
		flags.Seen = value
	case domain.ChangeKindFlagged:
		flags.Flagged = value
	case domain.ChangeKindAnswered:
		flags.Answered = value
	default:
		return fmt.Errorf("%q is not a flag", kind)
	}

	if flags == m.flags {
		return nil
	}

	_, err := w.s.queries.MessageUpdateFlags(ctx, w.tx, gen.MessageUpdateFlagsParams{
		Rowid:    int64(m.id),
		Seen:     flags.Seen,
		Flagged:  flags.Flagged,
		Answered: flags.Answered,
	})
	if err != nil {
		return fmt.Errorf("update message flags: %w", err)
	}

	m.flags = flags

	return w.putValueChange(ctx, m, kind, value)
}

// setInbox adds or removes the inbox role Gmail's \Inbox label gives the message, and
// records the change for the server.
func (w *localWrite) setInbox(ctx context.Context, m *writeMessage, inbox bool) error {
	if slices.Contains(m.labelRoles, domain.MailboxRoleInbox) == inbox {
		return nil
	}

	if inbox {
		err := w.s.queries.MessageLabelRoleCreate(ctx, w.tx, gen.MessageLabelRoleCreateParams{
			MessageRowid: int64(m.id),
			Role:         string(domain.MailboxRoleInbox),
		})
		if err != nil {
			return fmt.Errorf("create message label role: %w", err)
		}

		m.labelRoles = append(m.labelRoles, domain.MailboxRoleInbox)
	} else {
		err := w.s.queries.MessageLabelRoleDelete(ctx, w.tx, gen.MessageLabelRoleDeleteParams{
			MessageRowid: int64(m.id),
			Role:         string(domain.MailboxRoleInbox),
		})
		if err != nil {
			return fmt.Errorf("delete message label role: %w", err)
		}

		m.labelRoles = slices.DeleteFunc(m.labelRoles, func(r domain.MailboxRole) bool { return r == domain.MailboxRoleInbox })
	}

	if err := w.setRoles(ctx, m); err != nil {
		return err
	}

	return w.putValueChange(ctx, m, domain.ChangeKindInbox, inbox)
}

func (w *localWrite) putValueChange(ctx context.Context, m *writeMessage, kind domain.ChangeKind, value bool) error {
	row, err := w.s.queries.PendingChangeGetByMessageAndKind(ctx, w.tx, gen.PendingChangeGetByMessageAndKindParams{
		MessageRowid: int64(m.id),
		Kind:         string(kind),
	})
	switch {
	case err == nil:
		err = w.s.queries.PendingChangeUpdate(ctx, w.tx, gen.PendingChangeUpdateParams{ID: row.ID, Value: &value})
		if err != nil {
			return fmt.Errorf("update pending change: %w", err)
		}
	case isNoRowsError(err):
		_, err = w.s.queries.PendingChangeCreate(ctx, w.tx, gen.PendingChangeCreateParams{
			AccountID:    int64(m.accountID),
			MessageRowid: int64(m.id),
			Kind:         string(kind),
			Value:        &value,
		})
		if err != nil {
			return fmt.Errorf("create pending change: %w", err)
		}
	default:
		return fmt.Errorf("get pending change: %w", err)
	}

	w.threads.add(m.threadID)
	w.pending[m.accountID] = true

	return nil
}

// setGmailLabel adds or removes one of the message's Gmail labels, and records the
// change for the server. It reports whether the label changed.
func (w *localWrite) setGmailLabel(ctx context.Context, m *writeMessage, label domain.MailboxID, value bool) (bool, error) {
	if slices.Contains(m.gmailLabels, label) == value {
		return false, nil
	}

	if value {
		if err := w.s.addGmailLabel(ctx, w.tx, m.id, label); err != nil {
			return false, err
		}

		m.gmailLabels = append(m.gmailLabels, label)
	} else {
		if err := w.s.removeGmailLabel(ctx, w.tx, m.id, label); err != nil {
			return false, err
		}

		m.gmailLabels = slices.DeleteFunc(m.gmailLabels, func(l domain.MailboxID) bool { return l == label })
	}

	row, err := w.s.queries.PendingChangeGetLabel(ctx, w.tx, gen.PendingChangeGetLabelParams{
		MessageRowid: int64(m.id),
		ToMailboxID:  new(int64(label)),
	})
	switch {
	case err == nil:
		err = w.s.queries.PendingChangeUpdate(ctx, w.tx, gen.PendingChangeUpdateParams{ID: row.ID, Value: &value, ToMailboxID: row.ToMailboxID})
		if err != nil {
			return false, fmt.Errorf("update pending change: %w", err)
		}
	case isNoRowsError(err):
		_, err = w.s.queries.PendingChangeCreate(ctx, w.tx, gen.PendingChangeCreateParams{
			AccountID:    int64(m.accountID),
			MessageRowid: int64(m.id),
			Kind:         string(domain.ChangeKindLabel),
			Value:        &value,
			ToMailboxID:  new(int64(label)),
		})
		if err != nil {
			return false, fmt.Errorf("create pending change: %w", err)
		}
	default:
		return false, fmt.Errorf("get pending change: %w", err)
	}

	w.threads.add(m.threadID)
	w.pending[m.accountID] = true

	return true, nil
}

// moveMessage moves the message from the location from to the mailbox to. Until the
// server takes the move, the message sits in to at a placeholder UID. A message that
// waits for a move already gets that move's target changed instead. It reports whether
// the message moved.
func (w *localWrite) moveMessage(ctx context.Context, m *writeMessage, from domain.Location, to domain.MailboxID) (bool, error) {
	row, err := w.s.queries.PendingChangeGetByMessageAndKind(ctx, w.tx, gen.PendingChangeGetByMessageAndKindParams{
		MessageRowid: int64(m.id),
		Kind:         string(domain.ChangeKindMove),
	})
	switch {
	case err == nil:
		change := pendingChangeFromRow(row)
		// A message has one move at a time; another location of it stays.
		if from.UID != change.PlaceholderUID() {
			return false, nil
		}

		err = w.s.queries.PendingChangeUpdate(ctx, w.tx, gen.PendingChangeUpdateParams{
			ID:            row.ID,
			FromMailboxID: row.FromMailboxID,
			FromUid:       row.FromUid,
			ToMailboxID:   new(int64(to)),
		})
		if err != nil {
			return false, fmt.Errorf("update pending change: %w", err)
		}

		if err := w.relocate(ctx, from, domain.Location{MailboxID: to, UID: from.UID}); err != nil {
			return false, err
		}
	case isNoRowsError(err):
		// A placeholder without a move is a draft the server does not have yet; it
		// stays until it does.
		if from.UID < 0 {
			return false, nil
		}

		id, err := w.s.queries.PendingChangeCreate(ctx, w.tx, gen.PendingChangeCreateParams{
			AccountID:     int64(m.accountID),
			MessageRowid:  int64(m.id),
			Kind:          string(domain.ChangeKindMove),
			FromMailboxID: new(int64(from.MailboxID)),
			FromUid:       &from.UID,
			ToMailboxID:   new(int64(to)),
		})
		if err != nil {
			return false, fmt.Errorf("create pending change: %w", err)
		}

		placeholder := domain.PendingChange{ID: id}.PlaceholderUID()
		if err := w.relocate(ctx, from, domain.Location{MailboxID: to, UID: placeholder}); err != nil {
			return false, err
		}
	default:
		return false, fmt.Errorf("get pending change: %w", err)
	}

	for i, l := range m.locations {
		if l == from {
			m.locations[i].MailboxID = to
		}
	}

	if err := w.setRoles(ctx, m); err != nil {
		return false, err
	}

	w.threads.add(m.threadID)
	w.pending[m.accountID] = true

	return true, nil
}

func (w *localWrite) relocate(ctx context.Context, from, to domain.Location) error {
	n, err := w.s.queries.LocationMove(ctx, w.tx, gen.LocationMoveParams{
		ToMailboxID: int64(to.MailboxID),
		ToUid:       to.UID,
		MailboxID:   int64(from.MailboxID),
		Uid:         from.UID,
	})
	if err != nil {
		return fmt.Errorf("move location: %w", err)
	}

	if n == 0 {
		return domain.ErrLocationNotFound
	}

	return nil
}

// SetThreadsSeen marks the threads with ids read, every message of each, or unread, the
// newest received message of each. It returns domain.ErrThreadNotFound when a thread is
// gone, and changes nothing then.
func (s *MessageStore) SetThreadsSeen(ctx context.Context, ids []domain.ThreadID, seen bool) (domain.LocalChange, error) {
	return s.writeThreads(ctx, ids, func(ctx context.Context, w *localWrite, messages []*writeMessage) error {
		if !seen {
			return w.setFlag(ctx, newestReceived(messages), domain.ChangeKindSeen, false)
		}

		for _, m := range messages {
			if err := w.setFlag(ctx, m, domain.ChangeKindSeen, true); err != nil {
				return err
			}
		}

		return nil
	})
}

// SetThreadsFlagged flags the newest received message of each thread with ids, or
// unflags every message of each. It returns domain.ErrThreadNotFound when a thread is
// gone, and changes nothing then.
func (s *MessageStore) SetThreadsFlagged(ctx context.Context, ids []domain.ThreadID, flagged bool) (domain.LocalChange, error) {
	return s.writeThreads(ctx, ids, func(ctx context.Context, w *localWrite, messages []*writeMessage) error {
		if flagged {
			return w.setFlag(ctx, newestReceived(messages), domain.ChangeKindFlagged, true)
		}

		for _, m := range messages {
			if err := w.setFlag(ctx, m, domain.ChangeKindFlagged, false); err != nil {
				return err
			}
		}

		return nil
	})
}

// ArchiveThreads takes the inbox messages of the threads with ids out of the inbox:
// on Gmail by the \Inbox label, elsewhere into the archive mailbox. An account with no
// archive mailbox gets an Archive folder, which the server creates with the move. It
// returns domain.ErrThreadNotFound when a thread is gone, and changes nothing then.
func (s *MessageStore) ArchiveThreads(ctx context.Context, ids []domain.ThreadID) (domain.LocalChange, error) {
	return s.writeThreads(ctx, ids, func(ctx context.Context, w *localWrite, messages []*writeMessage) error {
		for _, m := range messages {
			if m.roles.Trashed() {
				continue
			}

			a, err := w.account(ctx, m.accountID)
			if err != nil {
				return err
			}

			if a.gmail {
				if !slices.Contains(m.labelRoles, domain.MailboxRoleInbox) {
					continue
				}

				if err := w.setInbox(ctx, m, false); err != nil {
					return err
				}

				w.move = append(w.move, domain.MovedMessage{MessageID: m.id, Role: new(domain.MailboxRoleInbox)})

				continue
			}

			from, ok := w.locationWithRole(a, m, domain.MailboxRoleInbox)
			if !ok {
				continue
			}

			archive, err := w.archiveMailbox(ctx, m.accountID, a)
			if err != nil {
				return err
			}

			moved, err := w.moveMessage(ctx, m, from, archive)
			if err != nil {
				return err
			}

			if moved {
				w.move = append(w.move, domain.MovedMessage{
					MessageID: m.id,
					Role:      new(domain.MailboxRoleInbox),
					MailboxID: &from.MailboxID,
				})
			}
		}

		return nil
	})
}

// DeleteThreads moves the messages of the threads with ids that are outside the trash
// to the trash mailbox. It returns domain.ErrThreadNotFound when a thread is gone, and
// domain.ErrNoTrashMailbox when an account has no trash, and changes nothing then.
func (s *MessageStore) DeleteThreads(ctx context.Context, ids []domain.ThreadID) (domain.LocalChange, error) {
	return s.writeThreads(ctx, ids, func(ctx context.Context, w *localWrite, messages []*writeMessage) error {
		for _, m := range messages {
			if m.roles.Trashed() {
				continue
			}

			a, err := w.account(ctx, m.accountID)
			if err != nil {
				return err
			}

			trash, ok := a.mailboxWithRole(domain.MailboxRoleTrash)
			if !ok {
				return domain.ErrNoTrashMailbox
			}

			role := m.roles.Shown()
			for _, from := range slices.Clone(m.locations) {
				if from.MailboxID == trash.ID {
					continue
				}

				moved, err := w.moveMessage(ctx, m, from, trash.ID)
				if err != nil {
					return err
				}

				if moved {
					w.move = append(w.move, domain.MovedMessage{MessageID: m.id, Role: role, MailboxID: &from.MailboxID})

					break
				}
			}
		}

		return nil
	})
}

// MoveThreads moves the messages of the threads with ids that their list shows to the
// mailbox with mailboxID: the messages outside the trash and the junk mailbox, or, in a
// thread with none there, the messages in them. Mail the person sent or drafted stays.
// On Gmail a label mailbox gets the label added and the inbox label removed, All Mail
// only the inbox label removed, and mail in the trash or junk goes back to All Mail
// first. It returns domain.ErrMailboxNotFound when the mailbox is gone,
// domain.ErrMailboxOfOtherAccount when a thread is of another account, and
// domain.ErrThreadNotFound when a thread is gone, and changes nothing then.
func (s *MessageStore) MoveThreads(ctx context.Context, ids []domain.ThreadID, mailboxID domain.MailboxID) (domain.LocalChange, error) {
	return s.writeThreads(ctx, ids, func(ctx context.Context, w *localWrite, messages []*writeMessage) error {
		a, err := w.account(ctx, messages[0].accountID)
		if err != nil {
			return err
		}

		target, ok := a.mailboxes[mailboxID]
		if !ok {
			return w.missingMailbox(ctx, mailboxID)
		}

		for _, m := range shownMessages(messages) {
			if err := w.moveTo(ctx, a, m, target); err != nil {
				return err
			}
		}

		return nil
	})
}

// SetThreadsJunk moves the messages of the threads with ids that their list shows to
// the junk mailbox, or, with junk false, their messages in the junk mailbox to the
// inbox; on Gmail, to All Mail with the inbox label. Mail the person sent or drafted
// stays. It returns domain.ErrThreadNotFound when a thread is gone, and
// domain.ErrNoJunkMailbox or domain.ErrNoInboxMailbox when an account has no such
// mailbox, and changes nothing then.
func (s *MessageStore) SetThreadsJunk(ctx context.Context, ids []domain.ThreadID, junk bool) (domain.LocalChange, error) {
	return s.writeThreads(ctx, ids, func(ctx context.Context, w *localWrite, messages []*writeMessage) error {
		a, err := w.account(ctx, messages[0].accountID)
		if err != nil {
			return err
		}

		if junk {
			target, ok := a.mailboxWithRole(domain.MailboxRoleJunk)
			if !ok {
				return domain.ErrNoJunkMailbox
			}

			for _, m := range shownMessages(messages) {
				if err := w.moveTo(ctx, a, m, target); err != nil {
					return err
				}
			}

			return nil
		}

		for _, m := range messages {
			if err := w.unjunk(ctx, a, m); err != nil {
				return err
			}
		}

		return nil
	})
}

// shownMessages returns the messages of a thread its list shows: those outside the
// trash and the junk mailbox, or all of them when none is.
func shownMessages(messages []*writeMessage) []*writeMessage {
	var shown []*writeMessage
	for _, m := range messages {
		if !m.roles.Trashed() && !m.roles.Junk() {
			shown = append(shown, m)
		}
	}

	if len(shown) == 0 {
		return messages
	}

	return shown
}

// missingMailbox names why an account has no mailbox with id: it is another account's,
// or it is gone.
func (w *localWrite) missingMailbox(ctx context.Context, id domain.MailboxID) error {
	if _, err := w.s.queries.MailboxGetByID(ctx, w.tx, int64(id)); err != nil {
		if isNoRowsError(err) {
			return domain.ErrMailboxNotFound
		}

		return fmt.Errorf("get mailbox by id: %w", err)
	}

	return domain.ErrMailboxOfOtherAccount
}

// moveTo moves the message to target, as MoveThreads describes, and records what an
// undo takes back.
func (w *localWrite) moveTo(ctx context.Context, a *writeAccount, m *writeMessage, target domain.Mailbox) error {
	if a.gmail {
		return w.gmailMoveTo(ctx, a, m, target)
	}

	if slices.ContainsFunc(m.locations, func(l domain.Location) bool { return l.MailboxID == target.ID }) {
		return nil
	}

	role := m.roles.Shown()
	for _, from := range slices.Clone(m.locations) {
		if r := a.role(from.MailboxID); r != nil && (*r == domain.MailboxRoleSent || *r == domain.MailboxRoleDrafts) {
			continue
		}

		moved, err := w.moveMessage(ctx, m, from, target.ID)
		if err != nil {
			return err
		}

		if moved {
			w.move = append(w.move, domain.MovedMessage{MessageID: m.id, Role: role, MailboxID: &from.MailboxID})

			return nil
		}
	}

	return nil
}

func (w *localWrite) gmailMoveTo(ctx context.Context, a *writeAccount, m *writeMessage, target domain.Mailbox) error {
	moved := domain.MovedMessage{MessageID: m.id, Role: m.roles.Shown()}
	changed := false

	if target.Role != nil && (*target.Role == domain.MailboxRoleTrash || *target.Role == domain.MailboxRoleJunk) {
		if m.roles.Sent() || slices.ContainsFunc(m.locations, func(l domain.Location) bool { return l.MailboxID == target.ID }) {
			return nil
		}

		for _, from := range slices.Clone(m.locations) {
			ok, err := w.moveMessage(ctx, m, from, target.ID)
			if err != nil {
				return err
			}

			if ok {
				moved.MailboxID = &from.MailboxID
				w.move = append(w.move, moved)

				break
			}
		}

		return nil
	}

	if m.roles.Trashed() || m.roles.Junk() {
		allMail, ok := a.mailboxWithRole(domain.MailboxRoleAll)
		if !ok {
			return domain.ErrMailboxNotFound
		}

		for _, from := range slices.Clone(m.locations) {
			if r := a.role(from.MailboxID); r == nil || (*r != domain.MailboxRoleTrash && *r != domain.MailboxRoleJunk) {
				continue
			}

			ok, err := w.moveMessage(ctx, m, from, allMail.ID)
			if err != nil {
				return err
			}

			if ok {
				moved.MailboxID = &from.MailboxID
				changed = true

				break
			}
		}
	}

	if target.Role == nil {
		added, err := w.setGmailLabel(ctx, m, target.ID, true)
		if err != nil {
			return err
		}

		if added {
			moved.LabelID = &target.ID
			changed = true
		}
	}

	if slices.Contains(m.labelRoles, domain.MailboxRoleInbox) {
		if err := w.setInbox(ctx, m, false); err != nil {
			return err
		}

		changed = true
	}

	if changed {
		w.move = append(w.move, moved)
	}

	return nil
}

// unjunk moves the message from the junk mailbox to the inbox: on Gmail to All Mail,
// with the inbox label.
func (w *localWrite) unjunk(ctx context.Context, a *writeAccount, m *writeMessage) error {
	from, ok := w.locationWithRole(a, m, domain.MailboxRoleJunk)
	if !ok {
		return nil
	}

	want := domain.MailboxRoleInbox
	if a.gmail {
		want = domain.MailboxRoleAll
	}

	to, ok := a.mailboxWithRole(want)
	if !ok {
		return domain.ErrNoInboxMailbox
	}

	moved, err := w.moveMessage(ctx, m, from, to.ID)
	if err != nil {
		return err
	}

	if !moved {
		return nil
	}

	w.move = append(w.move, domain.MovedMessage{MessageID: m.id, Role: new(domain.MailboxRoleJunk), MailboxID: &from.MailboxID})
	if !a.gmail {
		return nil
	}

	// Gmail takes the inbox label off mail in spam, whatever the last sync saw, so the
	// server is told even when the label is still here.
	if slices.Contains(m.labelRoles, domain.MailboxRoleInbox) {
		return w.putValueChange(ctx, m, domain.ChangeKindInbox, true)
	}

	return w.setInbox(ctx, m, true)
}

// UndoMove puts the messages of move back where they were, and takes off the Gmail
// labels it added. A message that is gone, or whose mailbox is gone, is skipped.
func (s *MessageStore) UndoMove(ctx context.Context, move domain.Move) (domain.LocalChange, error) {
	var change domain.LocalChange
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		w := s.newLocalWrite(tx)
		threads := map[domain.ThreadID][]*writeMessage{}
		for _, moved := range move {
			row, err := s.queries.MessageGetAccountAndThread(ctx, tx, int64(moved.MessageID))
			if err != nil {
				if isNoRowsError(err) {
					continue
				}

				return fmt.Errorf("get message: %w", err)
			}

			threadID := domain.ThreadID(row.ThreadID)
			if _, ok := threads[threadID]; !ok {
				threads[threadID], err = w.thread(ctx, threadID)
				if err != nil {
					return err
				}
			}

			i := slices.IndexFunc(threads[threadID], func(m *writeMessage) bool { return m.id == moved.MessageID })
			if i < 0 {
				continue
			}

			if err := w.undo(ctx, threads[threadID][i], moved); err != nil {
				return err
			}
		}

		change = w.result()

		return nil
	})
	if err != nil {
		return domain.LocalChange{}, err
	}

	return change, nil
}

func (w *localWrite) undo(ctx context.Context, m *writeMessage, moved domain.MovedMessage) error {
	a, err := w.account(ctx, m.accountID)
	if err != nil {
		return err
	}

	if moved.LabelID != nil {
		if _, err := w.setGmailLabel(ctx, m, *moved.LabelID, false); err != nil {
			return err
		}
	}

	inbox := moved.Role != nil && *moved.Role == domain.MailboxRoleInbox
	if moved.MailboxID != nil {
		to := *moved.MailboxID
		if _, ok := a.mailboxes[to]; !ok {
			return nil
		}

		if !slices.ContainsFunc(m.locations, func(l domain.Location) bool { return l.MailboxID == to }) {
			for _, from := range slices.Clone(m.locations) {
				ok, err := w.moveMessage(ctx, m, from, to)
				if err != nil {
					return err
				}

				if ok {
					break
				}
			}
		}
	}

	if !a.gmail || !inbox {
		return nil
	}

	// Gmail may drop \Inbox from mail it moves to the trash, so it is added again even
	// when the message kept it here.
	if slices.Contains(m.labelRoles, domain.MailboxRoleInbox) {
		return w.putValueChange(ctx, m, domain.ChangeKindInbox, true)
	}

	return w.setInbox(ctx, m, true)
}

// SetMessageAnswered marks the message with id answered, after a reply to it left. It
// returns domain.ErrMessageNotFound when the message is gone.
func (s *MessageStore) SetMessageAnswered(ctx context.Context, id domain.MessageID) (domain.LocalChange, error) {
	var change domain.LocalChange
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.MessageGetAccountAndThread(ctx, tx, int64(id))
		if err != nil {
			if isNoRowsError(err) {
				return domain.ErrMessageNotFound
			}

			return fmt.Errorf("get message: %w", err)
		}

		w := s.newLocalWrite(tx)
		messages, err := w.thread(ctx, domain.ThreadID(row.ThreadID))
		if err != nil {
			return err
		}

		i := slices.IndexFunc(messages, func(m *writeMessage) bool { return m.id == id })
		if i < 0 {
			return domain.ErrMessageNotFound
		}

		if err := w.setFlag(ctx, messages[i], domain.ChangeKindAnswered, true); err != nil {
			return err
		}

		change = w.result()

		return nil
	})
	if err != nil {
		return domain.LocalChange{}, err
	}

	return change, nil
}

func (s *MessageStore) writeThreads(ctx context.Context, ids []domain.ThreadID, write func(context.Context, *localWrite, []*writeMessage) error) (domain.LocalChange, error) {
	var change domain.LocalChange
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		w := s.newLocalWrite(tx)
		for _, id := range ids {
			messages, err := w.thread(ctx, id)
			if err != nil {
				return err
			}

			if len(messages) == 0 {
				continue
			}

			if err := write(ctx, w, messages); err != nil {
				return err
			}
		}

		change = w.result()

		return nil
	})
	if err != nil {
		return domain.LocalChange{}, err
	}

	return change, nil
}

func newestReceived(messages []*writeMessage) *writeMessage {
	roles := make([]domain.MessageRoles, len(messages))
	for i, m := range messages {
		roles[i] = m.roles
	}

	return messages[domain.NewestReceived(roles)]
}

func (w *localWrite) locationWithRole(a *writeAccount, m *writeMessage, role domain.MailboxRole) (domain.Location, bool) {
	for _, l := range m.locations {
		if r := a.role(l.MailboxID); r != nil && *r == role {
			return l, true
		}
	}

	return domain.Location{}, false
}

// archiveMailbox returns the account's archive mailbox, adding an Archive folder when
// it has none. The folder stays unsynced until the server has it.
func (w *localWrite) archiveMailbox(ctx context.Context, accountID domain.AccountID, a *writeAccount) (domain.MailboxID, error) {
	if mb, ok := a.mailboxWithRole(domain.MailboxRoleArchive); ok {
		return mb.ID, nil
	}

	for _, mb := range a.mailboxes {
		if strings.EqualFold(mb.Path, archiveMailboxPath) {
			mb.Role = new(domain.MailboxRoleArchive)
			if _, err := w.s.queries.MailboxUpdate(ctx, w.tx, mailboxUpdateParams(mb)); err != nil {
				return 0, fmt.Errorf("update mailbox: %w", err)
			}

			a.mailboxes[mb.ID] = mb

			return mb.ID, nil
		}
	}

	mb := domain.Mailbox{AccountID: accountID, Path: archiveMailboxPath, Role: new(domain.MailboxRoleArchive)}
	id, err := w.s.queries.MailboxCreate(ctx, w.tx, gen.MailboxCreateParams{
		AccountID: int64(accountID),
		Path:      mb.Path,
		Role:      (*string)(mb.Role),
	})
	if err != nil {
		return 0, fmt.Errorf("create mailbox: %w", err)
	}

	mb.ID = domain.MailboxID(id)
	a.mailboxes[mb.ID] = mb

	return mb.ID, nil
}

// ListPendingChanges returns the changes of the account with accountID that wait for
// the server, oldest first.
func (s *MessageStore) ListPendingChanges(ctx context.Context, accountID domain.AccountID) ([]domain.PendingChange, error) {
	rows, err := s.queries.PendingChangeListByAccount(ctx, s.db.reader, int64(accountID))
	if err != nil {
		return nil, fmt.Errorf("list pending changes: %w", err)
	}

	changes := make([]domain.PendingChange, len(rows))
	for i, row := range rows {
		changes[i] = pendingChangeFromRow(row)
	}

	return changes, nil
}

// ListMessageLocations returns where the message with id lives, placeholders of a
// pending move included.
func (s *MessageStore) ListMessageLocations(ctx context.Context, id domain.MessageID) ([]domain.Location, error) {
	rows, err := s.queries.LocationListByMessage(ctx, s.db.reader, int64(id))
	if err != nil {
		return nil, fmt.Errorf("list locations by message: %w", err)
	}

	locations := make([]domain.Location, len(rows))
	for i, row := range rows {
		locations[i] = domain.Location{MailboxID: domain.MailboxID(row.MailboxID), UID: row.Uid, MessageID: id}
	}

	return locations, nil
}

// ListPendingMoveUIDs returns the UIDs that pending moves take out of the mailbox with
// mailboxID, which the server still lists until the moves run.
func (s *MessageStore) ListPendingMoveUIDs(ctx context.Context, mailboxID domain.MailboxID) ([]int64, error) {
	rows, err := s.queries.PendingChangeListFromUIDsByMailbox(ctx, s.db.reader, new(int64(mailboxID)))
	if err != nil {
		return nil, fmt.Errorf("list pending move uids: %w", err)
	}

	uids := make([]int64, 0, len(rows))
	for _, uid := range rows {
		if uid != nil {
			uids = append(uids, *uid)
		}
	}

	return uids, nil
}

// CompletePendingChange records that the server took change, with what result says. A
// move's placeholder becomes the message's new location, or is dropped when the server
// did not name it. When a later write changed the change while the server worked on
// it, the change stays for the next run: a move then starts from where the server put
// the message. It returns the threads that changed, and whether a message may have
// lost its last location.
func (s *MessageStore) CompletePendingChange(ctx context.Context, change domain.PendingChange, result domain.ChangeResult) (domain.CompletedChange, error) {
	var completed domain.CompletedChange
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.PendingChangeGetByID(ctx, tx, change.ID)
		if err != nil {
			if isNoRowsError(err) {
				return nil
			}

			return fmt.Errorf("get pending change: %w", err)
		}

		current := pendingChangeFromRow(row)
		if change.Kind != domain.ChangeKindMove {
			if current.Version == change.Version {
				return s.deletePendingChange(ctx, tx, change.ID)
			}

			return nil
		}

		placeholder := domain.Location{MailboxID: current.To, UID: current.PlaceholderUID()}
		ran := change.From.MailboxID != change.To

		switch {
		case current.Version != change.Version && ran && result.MovedTo != nil:
			err := s.queries.PendingChangeUpdate(ctx, tx, gen.PendingChangeUpdateParams{
				ID:            current.ID,
				FromMailboxID: new(int64(result.MovedTo.MailboxID)),
				FromUid:       &result.MovedTo.UID,
				ToMailboxID:   new(int64(current.To)),
			})
			if err != nil {
				return fmt.Errorf("update pending change: %w", err)
			}

			return nil
		case current.Version != change.Version && !ran:
			return nil
		case !ran:
			err = s.replaceLocation(ctx, tx, placeholder, change.From)
		case result.MovedTo != nil:
			err = s.replaceLocation(ctx, tx, placeholder, *result.MovedTo)
		default:
			err = s.dropLocation(ctx, tx, placeholder)
			completed.Orphans = true
		}
		if err != nil {
			return err
		}

		if err := s.deletePendingChange(ctx, tx, change.ID); err != nil {
			return err
		}

		thread, err := s.queries.MessageGetAccountAndThread(ctx, tx, int64(change.MessageID))
		if err == nil {
			completed.Threads = []domain.ThreadID{domain.ThreadID(thread.ThreadID)}
		} else if !isNoRowsError(err) {
			return fmt.Errorf("get message: %w", err)
		}

		return nil
	})
	if err != nil {
		return domain.CompletedChange{}, err
	}

	return completed, nil
}

// replaceLocation moves the location from to to, or drops from when to already holds
// the message, as when a sync stored the new UID first.
func (s *MessageStore) replaceLocation(ctx context.Context, tx *sql.Tx, from, to domain.Location) error {
	_, err := s.queries.LocationMove(ctx, tx, gen.LocationMoveParams{
		ToMailboxID: int64(to.MailboxID),
		ToUid:       to.UID,
		MailboxID:   int64(from.MailboxID),
		Uid:         from.UID,
	})
	if err != nil {
		if isUniqueError(err, "locations.mailbox_id, locations.uid") {
			return s.dropLocation(ctx, tx, from)
		}

		return fmt.Errorf("move location: %w", err)
	}

	return nil
}

func (s *MessageStore) dropLocation(ctx context.Context, tx *sql.Tx, location domain.Location) error {
	_, err := s.queries.LocationDelete(ctx, tx, gen.LocationDeleteParams{
		MailboxID: int64(location.MailboxID),
		Uid:       location.UID,
	})
	if err != nil {
		return fmt.Errorf("delete location: %w", err)
	}

	return nil
}

func (s *MessageStore) deletePendingChange(ctx context.Context, tx *sql.Tx, id int64) error {
	if err := s.queries.PendingChangeDelete(ctx, tx, id); err != nil {
		return fmt.Errorf("delete pending change: %w", err)
	}

	return nil
}

// RevertPendingChange undoes change locally after the server refused it, so the
// message shows the state the server kept, and drops the change. A change that a later
// write changed stays for the next run. It returns the threads that changed.
func (s *MessageStore) RevertPendingChange(ctx context.Context, change domain.PendingChange) ([]domain.ThreadID, error) {
	var threads []domain.ThreadID
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.PendingChangeGetByID(ctx, tx, change.ID)
		if err != nil {
			if isNoRowsError(err) {
				return nil
			}

			return fmt.Errorf("get pending change: %w", err)
		}

		current := pendingChangeFromRow(row)
		if current.Version != change.Version {
			return nil
		}

		state, err := s.queries.MessageGetState(ctx, tx, int64(change.MessageID))
		if err != nil {
			if isNoRowsError(err) {
				return nil
			}

			return fmt.Errorf("get message state: %w", err)
		}

		flags := domain.MessageFlags{Seen: state.Seen, Flagged: state.Flagged, Answered: state.Answered}
		switch change.Kind {
		case domain.ChangeKindSeen:
			flags.Seen = !change.Value
		case domain.ChangeKindFlagged:
			flags.Flagged = !change.Value
		case domain.ChangeKindAnswered:
			flags.Answered = !change.Value
		case domain.ChangeKindInbox:
			err = s.queries.MessageLabelRoleDelete(ctx, tx, gen.MessageLabelRoleDeleteParams{
				MessageRowid: int64(change.MessageID),
				Role:         string(domain.MailboxRoleInbox),
			})
			if err == nil && !change.Value {
				err = s.queries.MessageLabelRoleCreate(ctx, tx, gen.MessageLabelRoleCreateParams{
					MessageRowid: int64(change.MessageID),
					Role:         string(domain.MailboxRoleInbox),
				})
			}
		case domain.ChangeKindMove:
			err = s.replaceLocation(ctx, tx, domain.Location{MailboxID: current.To, UID: current.PlaceholderUID()}, change.From)
		case domain.ChangeKindLabel:
			if change.Value {
				err = s.removeGmailLabel(ctx, tx, change.MessageID, change.To)
			} else {
				err = s.addGmailLabel(ctx, tx, change.MessageID, change.To)
			}
		}
		if err != nil {
			return fmt.Errorf("revert %s: %w", change.Kind, err)
		}

		_, err = s.queries.MessageUpdateFlags(ctx, tx, gen.MessageUpdateFlagsParams{
			Rowid:    int64(change.MessageID),
			Seen:     flags.Seen,
			Flagged:  flags.Flagged,
			Answered: flags.Answered,
		})
		if err != nil {
			return fmt.Errorf("update message flags: %w", err)
		}

		threads = []domain.ThreadID{domain.ThreadID(state.ThreadID)}

		return s.deletePendingChange(ctx, tx, change.ID)
	})
	if err != nil {
		return nil, err
	}

	return threads, nil
}

// DropPendingChange drops change, which can no longer run, such as a flag change of a
// message no mailbox on the server holds.
func (s *MessageStore) DropPendingChange(ctx context.Context, change domain.PendingChange) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.PendingChangeGetByID(ctx, tx, change.ID)
		if err != nil {
			if isNoRowsError(err) {
				return nil
			}

			return fmt.Errorf("get pending change: %w", err)
		}

		if row.Version != change.Version {
			return nil
		}

		return s.deletePendingChange(ctx, tx, change.ID)
	})
}

func pendingChangeFromRow(row gen.PendingChange) domain.PendingChange {
	change := domain.PendingChange{
		ID:        row.ID,
		AccountID: domain.AccountID(row.AccountID),
		MessageID: domain.MessageID(row.MessageRowid),
		Kind:      domain.ChangeKind(row.Kind),
		Version:   row.Version,
	}
	if row.Value != nil {
		change.Value = *row.Value
	}

	if row.FromMailboxID != nil && row.FromUid != nil {
		change.From = domain.Location{MailboxID: domain.MailboxID(*row.FromMailboxID), UID: *row.FromUid, MessageID: change.MessageID}
	}

	if row.ToMailboxID != nil {
		change.To = domain.MailboxID(*row.ToMailboxID)
	}

	return change
}
