package sync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
)

// firstSyncBatchesPerPass is how many batches of older mail one pass fetches from a
// mailbox in its first sync, so a long first sync never holds up new mail or the other
// mailboxes for long.
const firstSyncBatchesPerPass = 10

// archiveMailboxName is the folder that is the archive on a server that marks none.
const archiveMailboxName = "Archive"

// logoutTimeout limits how long a polite logout may take.
const logoutTimeout = 10 * time.Second

// errPasswordRefused is a password read skipped because the keychain refused the last
// one.
var errPasswordRefused = fmt.Errorf("read password: skipped until a restart: %w", keychain.ErrRefused)

// pauseError stops an account's sync until the person changes something on the server.
type pauseError struct {
	reason string
}

func (e *pauseError) Error() string {
	return e.reason
}

// accountSync syncs one account: runHeaders keeps the headers in step with the server,
// and runBodies fetches bodies in the background.
type accountSync struct {
	s       *Service
	account domain.Account
	logger  *slog.Logger
	cancel  context.CancelFunc

	// bodiesWanted holds a value when new headers may need bodies.
	bodiesWanted chan struct{}
	// changesWaiting holds a value when local writes wait for the server.
	changesWaiting chan struct{}
	// outboxWanted holds a value when a message may be due.
	outboxWanted chan struct{}
	// restartWanted holds a value when the header loop should connect again without
	// waiting.
	restartWanted chan struct{}

	// The state of the header loop's current connection.
	gmail bool
	// orphans is set when messages may have lost their last location.
	orphans bool
	counts  map[domain.MailboxID]mailboxCount
	// saved is set when a pass stored new messages, which have no body yet.
	saved bool
	// mailboxes are the mailboxes the connection syncs.
	mailboxes []*domain.Mailbox
	// draftsPath is the mailbox the server keeps drafts in, and draftsHome the synced
	// mailbox that lists them; empty and nil when the account has none.
	draftsPath string
	draftsHome *domain.Mailbox
	// examined is the path of the mailbox the last sync of a mailbox left open, empty
	// when another command opened one since.
	examined string
}

// mailboxCount is how many messages of a mailbox are stored, of how many the server has.
type mailboxCount struct {
	done  int64
	total int64
}

func newAccountSync(s *Service, a domain.Account, cancel context.CancelFunc) *accountSync {
	return &accountSync{
		s:              s,
		account:        a,
		logger:         s.logger.With(slog.Int64("account_id", int64(a.ID))),
		cancel:         cancel,
		bodiesWanted:   make(chan struct{}, 1),
		changesWaiting: make(chan struct{}, 1),
		outboxWanted:   make(chan struct{}, 1),
		restartWanted:  make(chan struct{}, 1),
		counts:         map[domain.MailboxID]mailboxCount{},
	}
}

func (a *accountSync) wake() {
	select {
	case a.changesWaiting <- struct{}{}:
	default:
	}
}

// restart makes each loop that waits after a failure try again now.
func (a *accountSync) restart() {
	for _, wanted := range []chan struct{}{a.restartWanted, a.bodiesWanted, a.outboxWanted} {
		select {
		case wanted <- struct{}{}:
		default:
		}
	}
}

// runHeaders syncs the account's headers until ctx ends, connecting again after an
// error.
func (a *accountSync) runHeaders(ctx context.Context) {
	delay := a.s.cfg.MinRetryDelay
	for {
		worked, err := a.syncHeaders(ctx)
		if ctx.Err() != nil || err == nil {
			return
		}

		if worked {
			delay = a.s.cfg.MinRetryDelay
		}

		// Servers close IDLE connections after a while; a connection that synced comes
		// back at once.
		if worked && errors.Is(err, imap.ErrServerClosed) {
			a.logger.InfoContext(ctx, "server closed the connection, connecting again")

			continue
		}

		// A refused keychain waits for a restart: asking again shows the prompt again.
		var retry <-chan time.Time
		if pause, ok := errors.AsType[*pauseError](err); ok {
			a.s.updateStatus(a.account.ID, func(st *accountStatus) {
				st.connected = false
				st.paused = pause.reason
			})
			a.logger.WarnContext(ctx, "account sync paused", slog.String("reason", pause.reason))
			retry = time.After(a.s.cfg.MaxRetryDelay)
		} else {
			problem, authFailed := a.describeError(err)
			a.s.updateStatus(a.account.ID, func(st *accountStatus) {
				st.connected = false
				st.paused = ""
				st.connectErr = err.Error()
				st.problem = problem
				st.authFailed = authFailed
			})

			if errors.Is(err, keychain.ErrRefused) {
				a.logger.WarnContext(ctx, "account sync failed, waiting for a restart", slog.Any("error", err))
			} else {
				wait := delay
				if authFailed {
					wait = a.s.cfg.MaxRetryDelay
				} else {
					delay = min(delay*2, a.s.cfg.MaxRetryDelay)
				}

				a.logger.WarnContext(ctx, "account sync failed",
					slog.Any("error", err),
					slog.Duration("retry_in", wait),
				)
				retry = time.After(wait)
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-a.restartWanted:
			delay = a.s.cfg.MinRetryDelay
		case <-retry:
		}
	}
}

// describeError says in plain words why the header loop failed, and whether the server
// refused the password or the keychain has none or refused it.
func (a *accountSync) describeError(err error) (string, bool) {
	if errors.Is(err, keychain.ErrNotFound) {
		return "Inbie has no password for this account. Sign in again.", true
	}

	if errors.Is(err, keychain.ErrRefused) {
		return "macOS did not let Inbie read this account's password from the keychain. Enter the password again.", true
	}

	failure, ok := account.DescribeLoginError(err, a.account.Provider(), a.account.IMAPHost)
	if !ok {
		return fmt.Sprintf("Inbie lost the connection to %s and will try again.", a.account.IMAPHost), false
	}

	return failure.Message, failure.Kind == account.LoginFailureRefused
}

// syncHeaders connects, then syncs and waits for changes until an error. It reports
// whether it synced at least once, which resets the wait before the next try.
func (a *accountSync) syncHeaders(ctx context.Context) (bool, error) {
	client, err := a.connect(ctx)
	if err != nil {
		return false, err
	}
	defer a.disconnect(ctx, client)

	a.gmail = client.SupportsGmail()
	a.orphans = false
	clear(a.counts)

	worked := false
	var mailboxes []*domain.Mailbox
	targets := mailboxes
	listMailboxes := true
	for {
		a.examined = ""
		if err := a.runPendingChanges(ctx, client); err != nil {
			return worked, fmt.Errorf("run pending changes: %w", err)
		}

		if listMailboxes {
			mailboxes, err = a.syncMailboxList(ctx, client)
			if err != nil {
				return worked, err
			}

			a.mailboxes = mailboxes

			targets = mailboxes
			a.s.updateStatus(a.account.ID, func(st *accountStatus) {
				st.connected = true
				st.connectErr = ""
				st.problem = ""
				st.authFailed = false
				st.paused = ""
			})

			// The password works, so a restart asked for before is done.
			select {
			case <-a.restartWanted:
			default:
			}
		}

		if err := a.syncDrafts(ctx, client); err != nil {
			return worked, fmt.Errorf("sync drafts: %w", err)
		}

		more, err := a.syncMailboxes(ctx, client, mailboxes, targets)
		if err != nil {
			return worked, err
		}

		worked = true
		if more {
			listMailboxes = false
			targets = mailboxes

			continue
		}

		idle := a.idleMailbox(mailboxes)
		start := time.Now()
		if err := a.waitForChanges(ctx, client, idle); err != nil {
			return worked, fmt.Errorf("wait for changes: %w", err)
		}

		// A change wakes IDLE before the poll interval: then only the watched mailbox,
		// or on Gmail both mailboxes, need a look, and the mailbox list stays.
		listMailboxes = idle == nil || time.Since(start) >= a.s.cfg.PollInterval
		targets = mailboxes
		if !listMailboxes && !a.gmail {
			targets = []*domain.Mailbox{idle}
		}
	}
}

// waitForChanges waits in IDLE on mailbox until the server reports a change or the poll
// interval passes, or just waits when IDLE is not possible.
func (a *accountSync) waitForChanges(ctx context.Context, client IMAPClient, mailbox *domain.Mailbox) error {
	if mailbox == nil || !client.SupportsIdle() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-a.changesWaiting:
			return nil
		case <-time.After(a.s.cfg.PollInterval):
			return nil
		}
	}

	// The mailbox the sync looked at last is still open, and mail that came since shows
	// when IDLE starts. Another one is opened, and mail that came after the sync looked
	// shows in its state, not in IDLE.
	if a.examined != mailbox.Path {
		state, err := client.ExamineMailbox(ctx, mailbox.Path)
		if err != nil {
			return err
		}

		if int64(state.UIDValidity) != mailbox.UIDValidity || (state.UIDNext != 0 && int64(state.UIDNext) != mailbox.UIDNext) ||
			int64(state.NumMessages) != a.counts[mailbox.ID].total || modSeqToInt(state.HighestModSeq) != mailbox.HighestModSeq {
			return nil
		}
	}

	stop := make(chan struct{})
	defer close(stop)

	go func() {
		select {
		case <-a.changesWaiting:
			client.Wake()
		case <-stop:
		}
	}()

	if err := client.Idle(ctx, a.s.cfg.PollInterval); err != nil {
		return fmt.Errorf("idle: %w", err)
	}

	return nil
}

// idleMailbox is the mailbox IDLE watches: the inbox, or All Mail on Gmail.
func (a *accountSync) idleMailbox(mailboxes []*domain.Mailbox) *domain.Mailbox {
	want := domain.MailboxRoleInbox
	if a.gmail {
		want = domain.MailboxRoleAll
	}

	for _, mb := range mailboxes {
		if mb.Role != nil && *mb.Role == want {
			return mb
		}
	}

	return nil
}

// readPassword reads the account's password. After the keychain refused it, it returns
// errPasswordRefused without asking again until the account restarts: each read may show
// a prompt.
func (a *accountSync) readPassword() (string, error) {
	read := a.s.passwordRead(a.account.ID)
	read.mu.Lock()
	defer read.mu.Unlock()

	if read.refused.Load() {
		return "", errPasswordRefused
	}

	password, err := a.s.keychain.ReadPassword(account.KeychainAccount(a.account.ID))
	if err != nil {
		if errors.Is(err, keychain.ErrRefused) {
			read.refused.Store(true)
		}

		return "", fmt.Errorf("read password: %w", err)
	}

	return password, nil
}

func (a *accountSync) connect(ctx context.Context) (IMAPClient, error) {
	password, err := a.readPassword()
	if err != nil {
		return nil, err
	}

	client, err := a.s.dialer.Dial(ctx, imap.Server{
		Host:     a.account.IMAPHost,
		Port:     a.account.IMAPPort,
		Security: a.account.IMAPSecurity,
	})
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	if err := client.Login(ctx, a.account.Username, password); err != nil {
		_ = client.Close()

		return nil, err
	}

	return client, nil
}

// disconnect logs out while ctx lasts, then closes the connection.
func (a *accountSync) disconnect(ctx context.Context, client IMAPClient) {
	if ctx.Err() == nil {
		logoutCtx, cancel := context.WithTimeout(ctx, logoutTimeout)
		if err := client.Logout(logoutCtx); err != nil {
			a.logger.DebugContext(ctx, "log out failed", slog.Any("error", err))
		}

		cancel()
	}

	_ = client.Close()
}

// roleOrder puts the inbox first, then the mailboxes people look at most.
var roleOrder = map[domain.MailboxRole]int{
	domain.MailboxRoleInbox:   0,
	domain.MailboxRoleAll:     1,
	domain.MailboxRoleSent:    2,
	domain.MailboxRoleDrafts:  3,
	domain.MailboxRoleArchive: 4,
	domain.MailboxRoleJunk:    5,
	domain.MailboxRoleTrash:   6,
}

func mailboxRank(mb *domain.Mailbox) int {
	if mb.Role == nil {
		return len(roleOrder)
	}

	return roleOrder[*mb.Role]
}

// gmailSyncedRoles are the Gmail mailboxes the sync reads: All Mail holds every message
// outside the trash and spam, and labels give the other roles.
var gmailSyncedRoles = []domain.MailboxRole{domain.MailboxRoleAll, domain.MailboxRoleTrash, domain.MailboxRoleJunk}

// syncMailboxList matches the stored mailboxes to the ones the server lists: it adds
// new ones, updates their roles and delimiters, and deletes the ones gone. It returns
// the mailboxes to sync. Elsewhere that is every mailbox that holds mail, but the
// virtual ones of copies, such as \All and \Flagged. On Gmail it syncs All Mail,
// Trash and Spam, and keeps the person's labels unsynced, since All Mail's label items
// say which mail they hold; it pauses the account, keeping its mail, when All Mail or
// Trash is hidden.
func (a *accountSync) syncMailboxList(ctx context.Context, client IMAPClient) ([]*domain.Mailbox, error) {
	listed, err := client.ListMailboxes(ctx)
	if err != nil {
		return nil, err
	}

	var wanted, labels []imap.Mailbox
	if a.gmail {
		if problem := account.GmailMailboxesProblem(listed); problem != "" {
			return nil, &pauseError{reason: problem}
		}

		roles := map[domain.MailboxRole]bool{}
		for _, mb := range listed {
			switch {
			case mb.NoSelect || mb.Virtual || strings.EqualFold(mb.Path, "INBOX"):
			case mb.Role == nil:
				labels = append(labels, mb)
			case slices.Contains(gmailSyncedRoles, *mb.Role) && !roles[*mb.Role]:
				roles[*mb.Role] = true
				wanted = append(wanted, mb)
			}
		}
	} else {
		hasArchive := false
		for _, mb := range listed {
			// A server's \All mailbox holds a second copy of every message elsewhere.
			if mb.NoSelect || mb.Virtual || (mb.Role != nil && *mb.Role == domain.MailboxRoleAll) {
				continue
			}

			hasArchive = hasArchive || (mb.Role != nil && *mb.Role == domain.MailboxRoleArchive)
			wanted = append(wanted, mb)
		}

		// A folder named Archive is the archive of a server that marks none, as the
		// one Archive creates, and one named Drafts keeps the drafts.
		hasDrafts := slices.ContainsFunc(wanted, func(mb imap.Mailbox) bool { return mb.Role != nil && *mb.Role == domain.MailboxRoleDrafts })
		for i, mb := range wanted {
			switch {
			case mb.Role != nil:
			case !hasArchive && strings.EqualFold(mb.Path, archiveMailboxName):
				wanted[i].Role = new(domain.MailboxRoleArchive)
				hasArchive = true
			case !hasDrafts && strings.EqualFold(mb.Path, draftsMailboxName):
				wanted[i].Role = new(domain.MailboxRoleDrafts)
				hasDrafts = true
			}
		}
	}

	stored, err := a.s.mailboxStore.ListMailboxesByAccount(ctx, a.account.ID)
	if err != nil {
		return nil, fmt.Errorf("list stored mailboxes: %w", err)
	}

	byPath := map[string]domain.Mailbox{}
	for _, mb := range stored {
		byPath[mb.Path] = mb
	}

	newLabel := false
	var mailboxes []*domain.Mailbox
	for i, w := range slices.Concat(wanted, labels) {
		mb, ok := byPath[w.Path]
		delete(byPath, w.Path)

		switch {
		case !ok:
			mb = domain.Mailbox{AccountID: a.account.ID, Path: w.Path, Delimiter: w.Delimiter, Role: w.Role}
			mb.ID, err = a.s.mailboxStore.CreateMailbox(ctx, mb)
			if err != nil {
				return nil, fmt.Errorf("create mailbox: %w", err)
			}

			newLabel = newLabel || i >= len(wanted)
		case !sameRole(mb.Role, w.Role) || mb.Delimiter != w.Delimiter:
			mb.Role, mb.Delimiter = w.Role, w.Delimiter
			if err := a.s.mailboxStore.UpdateMailbox(ctx, mb); err != nil {
				return nil, fmt.Errorf("update mailbox: %w", err)
			}
		}

		if i < len(wanted) {
			mailboxes = append(mailboxes, &mb)
		}
	}

	for _, gone := range byPath {
		// A folder Archive added locally waits for the move that creates it.
		if gone.UIDValidity == 0 && !a.gmail {
			continue
		}

		if err := a.s.mailboxStore.DeleteMailbox(ctx, gone.ID); err != nil && !errors.Is(err, domain.ErrMailboxNotFound) {
			return nil, fmt.Errorf("delete mailbox: %w", err)
		}

		delete(a.counts, gone.ID)
		a.orphans = true
		a.logger.InfoContext(ctx, "mailbox is gone from the server", slog.String("mailbox", gone.Path))
	}

	slices.SortStableFunc(mailboxes, func(x, y *domain.Mailbox) int {
		return cmp.Or(cmp.Compare(mailboxRank(x), mailboxRank(y)), cmp.Compare(x.Path, y.Path))
	})

	// Mail labeled before the label showed up gets its labels when All Mail's labels
	// are read again in full.
	if newLabel {
		if err := a.rereadGmailLabels(ctx, mailboxes); err != nil {
			return nil, err
		}
	}

	if err := a.cleanOrphans(ctx, mailboxes); err != nil {
		return nil, err
	}

	a.setDraftsMailboxes(listed, mailboxes)

	return mailboxes, nil
}

// rereadGmailLabels makes the next sync of All Mail fetch every message's labels.
func (a *accountSync) rereadGmailLabels(ctx context.Context, mailboxes []*domain.Mailbox) error {
	for _, mb := range mailboxes {
		if mb.Role == nil || *mb.Role != domain.MailboxRoleAll || mb.UIDValidity == 0 {
			continue
		}

		mb.HighestModSeq = 0
		if err := a.s.mailboxStore.UpdateMailbox(ctx, *mb); err != nil {
			return fmt.Errorf("update mailbox: %w", err)
		}
	}

	return nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

func sameRole(a, b *domain.MailboxRole) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// syncMailboxes syncs targets, which are among mailboxes, and reports whether a first
// sync has mail left for another pass.
func (a *accountSync) syncMailboxes(ctx context.Context, client IMAPClient, mailboxes, targets []*domain.Mailbox) (bool, error) {
	// The mailbox IDLE watches goes last, so it is still open when IDLE starts.
	idle := a.idleMailbox(mailboxes)
	targets = slices.Clone(targets)
	slices.SortStableFunc(targets, func(x, y *domain.Mailbox) int {
		return cmp.Compare(boolRank(x == idle), boolRank(y == idle))
	})

	more := false
	for _, mb := range targets {
		left, err := a.syncMailbox(ctx, client, mb)
		if err != nil {
			return false, fmt.Errorf("sync mailbox %q: %w", mb.Path, err)
		}

		more = more || left
	}

	if err := a.cleanOrphans(ctx, mailboxes); err != nil {
		return false, err
	}

	a.reportHeaders()
	a.wantBodies()

	return more, nil
}

// cleanOrphans deletes the messages no mailbox holds any more. On Gmail a message
// moving between All Mail and Trash leaves one before it shows in the other, so it
// waits until both mailboxes finished their first sync.
func (a *accountSync) cleanOrphans(ctx context.Context, mailboxes []*domain.Mailbox) error {
	if !a.orphans {
		return nil
	}

	if a.gmail {
		for _, mb := range mailboxes {
			if mb.SyncedAt == nil {
				return nil
			}
		}
	}

	deleted, err := a.s.messageStore.DeleteMessagesWithoutLocation(ctx, a.account.ID)
	if err != nil {
		return fmt.Errorf("delete messages without location: %w", err)
	}

	a.orphans = false
	a.s.attachments.deleteMessages(a.account.ID, deleted.Messages)
	a.s.publishThreads(deleted.Threads)

	return nil
}

func (a *accountSync) reportHeaders() {
	synced := true
	var done, total int64
	for _, mb := range a.mailboxes {
		synced = synced && mb.SyncedAt != nil
		c := a.counts[mb.ID]
		done += c.done
		total += max(c.total, c.done)
	}

	needBodies := a.saved && a.s.bodyBytes.Load() < a.s.cfg.BodyLimit
	a.saved = false
	a.s.updateStatus(a.account.ID, func(st *accountStatus) {
		st.headersSynced = synced
		st.headersDone = done
		st.headersTotal = total
		if needBodies {
			st.bodiesSynced = false
		}
	})
}

func (a *accountSync) wantBodies() {
	select {
	case a.bodiesWanted <- struct{}{}:
	default:
	}
}

// syncMailbox brings one mailbox in step with the server: it resets the mailbox when
// its UIDVALIDITY changed, stores new mail, continues the first sync newest first,
// applies flag changes, and forgets deleted mail. It reports whether the first sync has
// mail left.
func (a *accountSync) syncMailbox(ctx context.Context, client IMAPClient, mb *domain.Mailbox) (bool, error) {
	state, err := client.ExamineMailbox(ctx, mb.Path)
	if err != nil {
		return false, err
	}

	a.examined = mb.Path

	switch {
	case mb.UIDValidity == 0:
		mb.UIDValidity = int64(state.UIDValidity)
		mb.UIDNext = int64(state.UIDNext)
		mb.HighestModSeq = modSeqToInt(state.HighestModSeq)
		if err := a.s.mailboxStore.UpdateMailbox(ctx, *mb); err != nil {
			return false, fmt.Errorf("update mailbox: %w", err)
		}
	case mb.UIDValidity != int64(state.UIDValidity):
		a.logger.InfoContext(ctx, "mailbox uidvalidity changed, syncing it again",
			slog.String("mailbox", mb.Path),
			slog.Int64("old", mb.UIDValidity),
			slog.Int64("new", int64(state.UIDValidity)),
		)

		mb.UIDValidity = int64(state.UIDValidity)
		mb.UIDNext = int64(state.UIDNext)
		mb.HighestModSeq = modSeqToInt(state.HighestModSeq)
		mb.OldestSyncedUID = nil
		mb.SyncedAt = nil
		if err := a.s.mailboxStore.ResetMailbox(ctx, *mb); err != nil {
			return false, fmt.Errorf("reset mailbox: %w", err)
		}

		a.orphans = true
		if !a.gmail {
			if err := a.cleanOrphans(ctx, nil); err != nil {
				return false, err
			}
		}
	}

	stored, err := a.s.messageStore.CountLocations(ctx, mb.ID)
	if err != nil {
		return false, fmt.Errorf("count locations: %w", err)
	}

	a.counts[mb.ID] = mailboxCount{done: stored, total: int64(state.NumMessages)}

	wasSynced := mb.SyncedAt != nil
	more := false
	if !wasSynced || state.UIDNext == 0 || mb.UIDNext != int64(state.UIDNext) || stored != int64(state.NumMessages) {
		more, err = a.syncUIDs(ctx, client, mb, state)
		if err != nil {
			return false, err
		}
	}

	if err := a.syncFlags(ctx, client, mb, state, wasSynced); err != nil {
		return false, err
	}

	return more, nil
}

// syncUIDs compares the mailbox's UIDs with the stored ones: it stores new mail, fetches
// the next batches of the first sync, and forgets the UIDs the server no longer has.
func (a *accountSync) syncUIDs(ctx context.Context, client IMAPClient, mb *domain.Mailbox, state imap.MailboxState) (bool, error) {
	all, err := client.SearchUIDs(ctx, 1)
	if err != nil {
		return false, err
	}

	if mb.UIDNext == 0 {
		mb.UIDNext = 1
		if len(all) > 0 {
			mb.UIDNext = int64(all[len(all)-1]) + 1
		}
	}

	storedUIDs, err := a.s.messageStore.ListLocationUIDs(ctx, mb.ID)
	if err != nil {
		return false, fmt.Errorf("list location uids: %w", err)
	}

	movingUIDs, err := a.s.messageStore.ListPendingMoveUIDs(ctx, mb.ID)
	if err != nil {
		return false, fmt.Errorf("list pending move uids: %w", err)
	}

	// Mail a pending move takes out is still on the server, and is not new.
	stored := make(map[int64]bool, len(storedUIDs)+len(movingUIDs))
	for _, uid := range slices.Concat(storedUIDs, movingUIDs) {
		stored[uid] = true
	}

	var newUIDs, oldUIDs []uint32
	oldest := int64(math.MaxInt64)
	if mb.OldestSyncedUID != nil {
		oldest = *mb.OldestSyncedUID
	}

	for _, uid := range all {
		switch {
		case int64(uid) >= mb.UIDNext:
			newUIDs = append(newUIDs, uid)
		case mb.SyncedAt == nil && int64(uid) < oldest && !stored[int64(uid)]:
			oldUIDs = append(oldUIDs, uid)
		}
	}

	// Mail found after the mailbox's first sync came in while Inbie ran.
	arrives := mb.SyncedAt != nil && a.holdsInbox(mb)

	// New mail goes oldest first, so the saved UIDNEXT never passes mail not stored yet.
	for batch := range slices.Chunk(newUIDs, a.s.cfg.HeaderBatchSize) {
		saved, err := a.saveBatch(ctx, client, mb, batch, func(next *domain.Mailbox) {
			next.UIDNext = int64(batch[len(batch)-1]) + 1
		})
		if err != nil {
			return false, err
		}

		if arrives {
			if err := a.publishArrivals(ctx, mb, saved); err != nil {
				return false, err
			}
		}
	}

	if int64(state.UIDNext) > mb.UIDNext {
		mb.UIDNext = int64(state.UIDNext)
	}

	// The first sync goes newest first, so the list fills with recent mail first.
	slices.Reverse(oldUIDs)
	limit := min(len(oldUIDs), firstSyncBatchesPerPass*a.s.cfg.HeaderBatchSize)
	for batch := range slices.Chunk(oldUIDs[:limit], a.s.cfg.HeaderBatchSize) {
		_, err := a.saveBatch(ctx, client, mb, batch, func(next *domain.Mailbox) {
			oldest := int64(batch[len(batch)-1])
			next.OldestSyncedUID = &oldest
		})
		if err != nil {
			return false, err
		}
	}

	more := limit < len(oldUIDs)
	if mb.SyncedAt == nil && !more {
		now := time.Now().UTC().Truncate(time.Millisecond)
		mb.SyncedAt = &now
		a.logger.InfoContext(ctx, "mailbox first sync done", slog.String("mailbox", mb.Path))
	}

	if err := a.s.mailboxStore.UpdateMailbox(ctx, *mb); err != nil {
		return false, fmt.Errorf("update mailbox: %w", err)
	}

	onServer := make(map[int64]bool, len(all))
	for _, uid := range all {
		onServer[int64(uid)] = true
	}

	var gone []int64
	for _, uid := range storedUIDs {
		if !onServer[uid] {
			gone = append(gone, uid)
		}
	}

	if len(gone) == 0 {
		return more, nil
	}

	threads, err := a.s.messageStore.DeleteLocations(ctx, mb.ID, gone)
	if err != nil {
		return false, fmt.Errorf("delete locations: %w", err)
	}

	c := a.counts[mb.ID]
	c.done -= int64(len(gone))
	a.counts[mb.ID] = c
	a.orphans = true
	a.s.publishThreads(threads)
	if !a.gmail {
		if err := a.cleanOrphans(ctx, nil); err != nil {
			return false, err
		}
	}

	return more, nil
}

// saveBatch fetches the headers of uids and stores them with the mailbox's state after
// update, in one transaction. It returns the messages it fetched.
func (a *accountSync) saveBatch(ctx context.Context, client IMAPClient, mb *domain.Mailbox, uids []uint32, update func(*domain.Mailbox)) ([]domain.LocatedMessage, error) {
	headers, err := client.FetchHeaders(ctx, uids)
	if err != nil {
		return nil, err
	}

	messages := make([]domain.LocatedMessage, 0, len(headers))
	for _, h := range headers {
		messages = append(messages, a.locatedMessage(ctx, h))
	}

	next := *mb
	update(&next)
	threads, err := a.s.messageStore.SaveMailboxMessages(ctx, next, messages)
	if err != nil {
		return nil, fmt.Errorf("save messages: %w", err)
	}

	*mb = next
	a.saved = a.saved || len(messages) > 0
	c := a.counts[mb.ID]
	c.done += int64(len(messages))
	a.counts[mb.ID] = c
	a.s.publishThreads(threads)
	a.reportHeaders()

	return messages, nil
}

// holdsInbox reports whether new mail in mb can be inbox mail: the inbox, or All Mail
// on Gmail, where the inbox is a label.
func (a *accountSync) holdsInbox(mb *domain.Mailbox) bool {
	if mb.Role == nil {
		return false
	}

	if a.gmail {
		return *mb.Role == domain.MailboxRoleAll
	}

	return *mb.Role == domain.MailboxRoleInbox
}

// publishArrivals tells the subscribers about the unread inbox mail among messages,
// which just came into mb.
func (a *accountSync) publishArrivals(ctx context.Context, mb *domain.Mailbox, messages []domain.LocatedMessage) error {
	var arrived []domain.LocatedMessage
	for _, m := range messages {
		if m.Message.Flags.Seen {
			continue
		}

		// On Gmail, All Mail also holds mail that skipped the inbox or was sent.
		if a.gmail && !slices.Contains(m.Message.LabelRoles, domain.MailboxRoleInbox) {
			continue
		}

		arrived = append(arrived, m)
	}

	if len(arrived) == 0 {
		return nil
	}

	uids := make([]int64, len(arrived))
	for i, m := range arrived {
		uids[i] = m.UID
	}

	threads, err := a.s.messageStore.ListThreadIDsByUIDs(ctx, mb.ID, uids)
	if err != nil {
		return fmt.Errorf("list arrived threads: %w", err)
	}

	arrivals := make([]domain.Arrival, 0, len(arrived))
	for _, m := range arrived {
		threadID, ok := threads[m.UID]
		if !ok {
			continue
		}

		arrival := domain.Arrival{AccountID: a.account.ID, ThreadID: threadID, Subject: m.Message.Subject}
		for _, address := range m.Message.Addresses {
			switch {
			case address.Kind == domain.AddressKindFrom && arrival.From.Email == "":
				arrival.From = address
			case address.Kind == domain.AddressKindDeliveredTo && arrival.DeliveredTo == "":
				arrival.DeliveredTo = address.Email
			}
		}

		arrivals = append(arrivals, arrival)
	}

	a.s.publishArrivals(arrivals)

	return nil
}

func (a *accountSync) locatedMessage(ctx context.Context, h imap.MessageHeader) domain.LocatedMessage {
	m, err := mime.ParseHeader(h.Envelope, h.HeaderFields)
	if err != nil {
		a.logger.DebugContext(ctx, "message header fields unreadable",
			slog.Int64("uid", int64(h.UID)),
			slog.Any("error", err),
		)
		m, _ = mime.ParseHeader(h.Envelope, nil)
	}

	m.ReceivedAt = h.InternalDate.UTC()
	if h.InternalDate.IsZero() {
		m.ReceivedAt = time.Now().UTC()
		if m.SentAt != nil {
			m.ReceivedAt = *m.SentAt
		}
	}

	m.Size = h.Size
	m.Flags = h.Flags
	m.HasAttachments = h.Structure.HasAttachments()

	located := domain.LocatedMessage{UID: int64(h.UID)}
	if h.Gmail != nil {
		msgID, thrID := h.Gmail.MessageID, h.Gmail.ThreadID
		m.GmailMessageID = &msgID
		m.LabelRoles = imap.GmailLabelRoles(h.Gmail.Labels)
		m.GmailLabels = imap.GmailUserLabels(h.Gmail.Labels)
		located.GmailThreadID = &thrID
	}

	located.Message = m

	return located
}

// syncFlags applies flag changes. With CONDSTORE it fetches the flags changed since the
// saved HIGHESTMODSEQ, then saves the new one; without, it fetches every flag of a
// mailbox whose first sync is done.
func (a *accountSync) syncFlags(ctx context.Context, client IMAPClient, mb *domain.Mailbox, state imap.MailboxState, synced bool) error {
	var changedSince uint64
	switch {
	case state.HighestModSeq != 0:
		if mb.HighestModSeq == modSeqToInt(state.HighestModSeq) {
			return nil
		}

		changedSince = 1
		if mb.HighestModSeq > 0 {
			changedSince = uint64(mb.HighestModSeq)
		}
	case !synced:
		return nil
	}

	flags, err := client.FetchFlags(ctx, changedSince)
	if err != nil {
		return err
	}

	states := make([]domain.MessageState, 0, len(flags))
	for _, f := range flags {
		s := domain.MessageState{UID: int64(f.UID), Flags: f.Flags}
		if f.GmailLabels != nil {
			s.LabelRoles = imap.GmailLabelRoles(f.GmailLabels)
			s.GmailLabels = imap.GmailUserLabels(f.GmailLabels)
		}

		states = append(states, s)
	}

	threads, err := a.s.messageStore.UpdateMessageStates(ctx, mb.ID, states)
	if err != nil {
		return fmt.Errorf("update message states: %w", err)
	}

	a.s.publishThreads(threads)

	if state.HighestModSeq != 0 {
		mb.HighestModSeq = modSeqToInt(state.HighestModSeq)
		if err := a.s.mailboxStore.UpdateMailbox(ctx, *mb); err != nil {
			return fmt.Errorf("update mailbox: %w", err)
		}
	}

	return nil
}

// modSeqToInt keeps a modification sequence in an INTEGER column. RFC 7162 limits them
// to 63 bits.
func modSeqToInt(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}

	return int64(v)
}
