package sync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

// bodyBatchSize is how many bodies one round of the background fetch asks for.
const bodyBatchSize = 50

// maxPartBytes cuts a text part short. Longer text is rare and mostly generated, and
// the start of it is enough to read and search.
const maxPartBytes = 1 << 20

// runBodies fetches the bodies of the account's messages in the background, newest
// first, over a connection of its own, until ctx ends or the body limit is reached. It
// waits for new headers when every message has a body.
func (a *accountSync) runBodies(ctx context.Context) {
	delay := a.s.cfg.MinRetryDelay
	for {
		fetched, err := a.fetchMissingBodies(ctx)
		if ctx.Err() != nil {
			return
		}

		// A refused keychain waits for a restart or new headers, which wake bodiesWanted.
		var retry <-chan time.Time
		if err != nil {
			if errors.Is(err, keychain.ErrRefused) {
				a.logger.WarnContext(ctx, "body fetch failed, waiting for a restart", slog.Any("error", err))
			} else {
				a.logger.WarnContext(ctx, "body fetch failed",
					slog.Any("error", err),
					slog.Duration("retry_in", delay),
				)
				retry = time.After(delay)
				delay = min(delay*2, a.s.cfg.MaxRetryDelay)
			}
		} else {
			delay = a.s.cfg.MinRetryDelay
			if fetched {
				continue
			}

			retry = time.After(a.s.cfg.PollInterval)
		}

		select {
		case <-ctx.Done():
			return
		case <-a.bodiesWanted:
		case <-retry:
		}
	}
}

// fetchMissingBodies fetches the bodies still missing, newest first, and reports whether
// it stored any. A message it cannot fetch now is skipped until the next round.
func (a *accountSync) fetchMissingBodies(ctx context.Context) (bool, error) {
	if a.s.bodyBytes.Load() >= a.s.cfg.BodyLimit {
		a.reportBodies(true, 0, 0)

		return false, nil
	}

	missing, err := a.s.messageStore.CountMessagesWithoutBody(ctx, a.account.ID)
	if err != nil {
		return false, fmt.Errorf("count messages without body: %w", err)
	}

	locations, err := a.s.messageStore.ListMessagesWithoutBody(ctx, domain.MissingBodyFilter{
		AccountID: a.account.ID,
		Limit:     bodyBatchSize,
	})
	if err != nil {
		return false, fmt.Errorf("list messages without body: %w", err)
	}

	if len(locations) == 0 {
		a.reportBodies(true, 0, 0)

		return false, nil
	}

	a.reportBodies(false, 0, missing)

	client, err := a.connect(ctx)
	if err != nil {
		return false, err
	}
	defer a.disconnect(ctx, client)

	var done int64
	for len(locations) > 0 && a.s.bodyBytes.Load() < a.s.cfg.BodyLimit {
		saved, err := a.fetchBodies(ctx, client, locations)
		if err != nil {
			return done > 0, err
		}

		done += int64(saved)
		if done >= missing {
			// Headers stored since the count need bodies too.
			left, err := a.s.messageStore.CountMessagesWithoutBody(ctx, a.account.ID)
			if err != nil {
				return true, fmt.Errorf("count messages without body: %w", err)
			}

			missing = done + left
		}

		a.reportBodies(false, done, missing)

		before := locations[len(locations)-1].MessageID
		locations, err = a.s.messageStore.ListMessagesWithoutBody(ctx, domain.MissingBodyFilter{
			AccountID: a.account.ID,
			Before:    &before,
			Limit:     bodyBatchSize,
		})
		if err != nil {
			return done > 0, fmt.Errorf("list messages without body: %w", err)
		}
	}

	if a.s.bodyBytes.Load() >= a.s.cfg.BodyLimit {
		a.logger.InfoContext(ctx, "body limit reached, older bodies stay on the server",
			slog.Int64("limit_bytes", a.s.cfg.BodyLimit),
		)
	}

	return done > 0, nil
}

func (a *accountSync) reportBodies(synced bool, done, total int64) {
	a.s.updateStatus(a.account.ID, func(st *accountStatus) {
		st.bodiesSynced = synced
		st.bodiesDone = done
		st.bodiesTotal = total
	})
}

// fetchBodies fetches and stores the bodies of the messages at locations: their text
// parts only, as their structure names them. It returns how many it stored.
func (a *accountSync) fetchBodies(ctx context.Context, client IMAPClient, locations []domain.Location) (int, error) {
	mailboxes, err := a.s.mailboxStore.ListMailboxesByAccount(ctx, a.account.ID)
	if err != nil {
		return 0, fmt.Errorf("list mailboxes: %w", err)
	}

	paths := map[domain.MailboxID]string{}
	for _, mb := range mailboxes {
		paths[mb.ID] = mb.Path
	}

	var order []domain.MailboxID
	byMailbox := map[domain.MailboxID][]domain.Location{}
	for _, loc := range locations {
		if _, ok := paths[loc.MailboxID]; !ok {
			continue
		}

		if _, ok := byMailbox[loc.MailboxID]; !ok {
			order = append(order, loc.MailboxID)
		}

		byMailbox[loc.MailboxID] = append(byMailbox[loc.MailboxID], loc)
	}

	saved := 0
	for _, id := range order {
		n, err := a.fetchMailboxBodies(ctx, client, paths[id], byMailbox[id])
		saved += n
		if err != nil {
			return saved, err
		}
	}

	return saved, nil
}

func (a *accountSync) fetchMailboxBodies(ctx context.Context, client IMAPClient, path string, locations []domain.Location) (int, error) {
	if _, err := client.ExamineMailbox(ctx, path); err != nil {
		return 0, err
	}

	ids := map[uint32]domain.MessageID{}
	uids := make([]uint32, 0, len(locations))
	for _, loc := range locations {
		uid := uidFromInt(loc.UID)
		ids[uid] = loc.MessageID
		uids = append(uids, uid)
	}

	structures, err := client.FetchStructures(ctx, uids)
	if err != nil {
		return 0, err
	}

	// Messages whose text sits in the same parts are fetched together. Each is decoded
	// with its own parts, since their encodings and charsets differ.
	type group struct {
		paths [][]int
		uids  []uint32
	}

	var keys []string
	groups := map[string]*group{}
	for _, uid := range uids {
		structure, ok := structures[uid]
		if !ok {
			continue
		}

		parts := structure.TextParts()
		key := partsKey(parts)
		g, ok := groups[key]
		if !ok {
			g = &group{}
			for _, p := range parts {
				g.paths = append(g.paths, p.Path)
			}

			groups[key] = g
			keys = append(keys, key)
		}

		g.uids = append(g.uids, uid)
	}

	saved := 0
	for _, key := range keys {
		g := groups[key]
		data, err := client.FetchParts(ctx, imap.FetchPartsParams{UIDs: g.uids, Paths: g.paths, MaxBytes: maxPartBytes})
		if err != nil {
			return saved, err
		}

		for _, uid := range g.uids {
			parts := structures[uid].TextParts()
			fetched := make([]mime.FetchedPart, 0, len(parts))
			for i, p := range parts {
				if partData := data[uid]; partData != nil && partData[i] != nil {
					fetched = append(fetched, mime.FetchedPart{Part: p, Data: partData[i]})
				}
			}

			stored, err := a.storeBody(ctx, ids[uid], structures[uid], fetched)
			if err != nil {
				return saved, err
			}

			if stored {
				saved++
			}
		}
	}

	return saved, nil
}

// storeBody parses and stores a body. A body that cannot be parsed is stored with its
// attachments only, so it is not fetched again and again.
func (a *accountSync) storeBody(ctx context.Context, id domain.MessageID, structure mime.Part, parts []mime.FetchedPart) (bool, error) {
	body, err := mime.ParseBody(structure, parts)
	if err != nil {
		a.logger.DebugContext(ctx, "message body unreadable",
			slog.Int64("message_id", int64(id)),
			slog.Any("error", err),
		)
		body = domain.MessageBody{Attachments: structure.Attachments()}
	}

	body.MessageID = id
	if err := a.s.messageStore.PutMessageBody(ctx, body); err != nil {
		if errors.Is(err, domain.ErrMessageNotFound) {
			return false, nil
		}

		return false, fmt.Errorf("put message body: %w", err)
	}

	a.s.bodyBytes.Add(bodySize(body))

	return true, nil
}

func bodySize(body domain.MessageBody) int64 {
	n := len(body.Text) + len(body.Quoted) + len(strings.Join(body.AttachmentNames(), "\n"))
	if body.HTML != nil {
		n += len(*body.HTML)
	}

	return int64(n)
}

func partsKey(parts []mime.Part) string {
	var b strings.Builder
	for _, p := range parts {
		fmt.Fprint(&b, p.Path, ";")
	}

	return b.String()
}

// uidFromInt turns a stored UID back into an IMAP one. Stored UIDs come from the server,
// so they always fit.
func uidFromInt(v int64) uint32 {
	if v < 0 || v > int64(^uint32(0)) {
		return 0
	}

	return uint32(v)
}

// maxServerMatches is how many matches of a server search, newest first, get their
// bodies fetched in each account.
const maxServerMatches = 500

// searchServer runs params on the account's server in the mailboxes the filter can
// match, and fetches the bodies of the newest matches stored without one.
func (a *accountSync) searchServer(ctx context.Context, params SearchServerParams) error {
	mailboxes, err := a.s.mailboxStore.ListMailboxesByAccount(ctx, a.account.ID)
	if err != nil {
		return fmt.Errorf("list mailboxes: %w", err)
	}

	client, err := a.connect(ctx)
	if err != nil {
		return err
	}
	defer a.disconnect(ctx, client)

	gmail := client.SupportsGmail()
	if gmail && strings.TrimSpace(params.Query) == "" {
		return nil
	}

	query := imap.SearchQuery{Raw: params.Query, Filter: params.Filter}
	seen := map[domain.MessageID]bool{}
	var found []domain.Location
	for _, mb := range searchMailboxes(mailboxes, params.Filter, gmail) {
		if _, err := client.ExamineMailbox(ctx, mb.Path); err != nil {
			return err
		}

		uids, err := client.SearchMessages(ctx, query)
		if err != nil {
			return err
		}

		// UIDs grow with arrival, so the highest are the newest.
		uids = uids[max(0, len(uids)-maxServerMatches):]
		stored := make([]int64, len(uids))
		for i, uid := range uids {
			stored[i] = int64(uid)
		}

		locations, err := a.s.messageStore.ListLocationsWithoutBodyByUIDs(ctx, mb.ID, stored)
		if err != nil {
			return fmt.Errorf("list locations without body: %w", err)
		}

		for _, loc := range locations {
			if !seen[loc.MessageID] {
				seen[loc.MessageID] = true
				found = append(found, loc)
			}
		}
	}

	if len(found) == 0 {
		return nil
	}

	slices.SortFunc(found, func(x, y domain.Location) int { return cmp.Compare(y.MessageID, x.MessageID) })
	found = found[:min(len(found), maxServerMatches)]

	saved, fetchErr := a.fetchBodies(ctx, client, found)
	if saved > 0 {
		ids := make([]domain.MessageID, len(found))
		for i, loc := range found {
			ids[i] = loc.MessageID
		}

		threads, err := a.s.messageStore.ListThreadIDsByMessageIDs(ctx, ids)
		if err != nil {
			return errors.Join(fetchErr, fmt.Errorf("list thread ids: %w", err))
		}

		a.s.publishThreads(threads)
	}

	if fetchErr != nil {
		return fmt.Errorf("fetch bodies: %w", fetchErr)
	}

	return nil
}

// searchMailboxes returns the mailboxes a server search of filter looks in. Gmail's All
// Mail holds everything outside the trash and spam, and Gmail's labels give the other
// roles. On other servers the mailboxes with the filter's role or the filter's mailbox
// are searched, or every mailbox but the trash and junk. The trash and junk join for
// in:trash, in:junk and in:anywhere.
func searchMailboxes(mailboxes []domain.Mailbox, filter domain.SearchFilter, gmail bool) []domain.Mailbox {
	scope := filter.TrashScope()

	var picked []domain.Mailbox
	for _, mb := range mailboxes {
		trash := mb.Role != nil && *mb.Role == domain.MailboxRoleTrash
		junk := mb.Role != nil && *mb.Role == domain.MailboxRoleJunk
		switch {
		case trash || junk:
			if !scope.Includes(trash, junk) {
				continue
			}
		case scope == domain.TrashScopeOnly || scope == domain.TrashScopeJunk:
			continue
		case gmail:
			if mb.Role == nil || *mb.Role != domain.MailboxRoleAll {
				continue
			}
		case filter.MailboxID != nil:
			if mb.ID != *filter.MailboxID {
				continue
			}
		case filter.Role != nil && !filter.Anywhere:
			if mb.Role == nil || *mb.Role != *filter.Role {
				continue
			}
		}

		picked = append(picked, mb)
	}

	return picked
}
