package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

var searchColumns = map[domain.SearchColumn]string{
	domain.SearchColumnSubject:     "subject",
	domain.SearchColumnFrom:        "from_text",
	domain.SearchColumnTo:          "to_text",
	domain.SearchColumnAttachments: "attachments",
}

const (
	fromKinds = "'from'"
	toKinds   = "'to', 'cc', 'bcc', 'delivered_to'"
	// roleIDs and hasRole take the three arguments roleArgs returns: a message has a
	// role through a Gmail label or through a mailbox that holds it.
	roleIDs = "SELECT message_rowid FROM message_label_roles WHERE role = ?" +
		" UNION ALL SELECT l.message_rowid FROM mailboxes mb JOIN locations l ON l.account_id = mb.account_id AND l.mailbox_id = mb.id WHERE mb.role IN (?, ?)"
	hasRole = "(EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = m.rowid AND r.role = ?)" +
		" OR EXISTS (SELECT 1 FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id WHERE l.message_rowid = m.rowid AND mb.role IN (?, ?)))"
	// mailboxIDs and inMailbox take a mailbox ID twice: a message is in a mailbox
	// through a location or a Gmail label.
	mailboxIDs = "SELECT message_rowid FROM locations WHERE mailbox_id = ?" +
		" UNION ALL SELECT message_rowid FROM message_gmail_labels WHERE mailbox_id = ?"
	inMailbox = "(EXISTS (SELECT 1 FROM locations l WHERE l.message_rowid = m.rowid AND l.mailbox_id = ?)" +
		" OR EXISTS (SELECT 1 FROM message_gmail_labels g WHERE g.message_rowid = m.rowid AND g.mailbox_id = ?))"
)

// hiddenRoles are the roles whose mail other lists leave out.
var hiddenRoles = []domain.MailboxRole{domain.MailboxRoleTrash, domain.MailboxRoleJunk}

// writeHidden leaves out the mail in the trash and the junk mailbox that scope does not
// count.
func writeHidden(b *strings.Builder, args []any, scope domain.TrashScope) []any {
	for _, role := range hiddenRoles {
		switch {
		case scope == domain.TrashScopeAll:
		case scope == domain.TrashScopeOnly && role == domain.MailboxRoleTrash:
		case scope == domain.TrashScopeJunk && role == domain.MailboxRoleJunk:
		default:
			b.WriteString(" AND NOT " + hasRole)
			args = append(args, roleArgs(role)...)
		}
	}

	return args
}

// roleArgs returns the arguments of roleIDs and hasRole for a role. Gmail has no
// archive mailbox, so its All Mail stands in for one; sync keeps an All Mail mailbox
// only on Gmail.
func roleArgs(role domain.MailboxRole) []any {
	mailboxRole := role
	if role == domain.MailboxRoleArchive {
		mailboxRole = domain.MailboxRoleAll
	}

	return []any{string(role), string(role), string(mailboxRole)}
}

// sparseRoleSize is the number of messages under which a role is read whole and its
// IDs checked from memory. A role with more messages is common enough that walking
// messages newest first and checking each one's role finds a page quickly.
var sparseRoleSize = 10_000

// SearchStore finds messages through the full-text index.
type SearchStore struct {
	db *DB
}

// NewSearchStore creates a SearchStore on db.
func NewSearchStore(db *DB) *SearchStore {
	return &SearchStore{db: db}
}

// SearchMessages returns the messages filter selects, newest first, at most
// filter.Limit of them, each with its thread.
func (s *SearchStore) SearchMessages(ctx context.Context, filter domain.SearchFilter) ([]domain.MessageMatch, error) {
	if err := checkSearchFilter(filter); err != nil {
		return nil, fmt.Errorf("check search filter: %w", err)
	}

	matches := make([]domain.MessageMatch, 0, filter.Limit)
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		var sparse *sparseSet
		// A thread's few messages are checked for the role or the mailbox one by one. A
		// mailbox is the narrower of the two.
		if len(filter.ThreadIDs) == 0 && (filter.MailboxID != nil || filter.Role != nil) {
			var (
				size sparseSize
				err  error
			)
			if filter.MailboxID != nil {
				size, err = getSetSize(ctx, tx, mailboxIDs, mailboxArgs(*filter.MailboxID))
			} else {
				size, err = getSetSize(ctx, tx, roleIDs, roleArgs(*filter.Role))
			}
			if err != nil {
				return err
			}

			if size.count == 0 {
				return nil
			}

			if size.count < sparseRoleSize {
				sparse = &sparseSet{ids: size.ids, mailbox: filter.MailboxID != nil}
			}
		}

		query, args := searchQuery(filter, sparse)
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("search messages: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var m domain.MessageMatch
			if err := rows.Scan(&m.ID, &m.ThreadID); err != nil {
				return fmt.Errorf("scan message match: %w", err)
			}

			matches = append(matches, m)
		}

		if err := rows.Err(); err != nil {
			return fmt.Errorf("read search results: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return matches, nil
}

func checkSearchFilter(filter domain.SearchFilter) error {
	if filter.Limit <= 0 {
		return errors.New("limit must be greater than 0")
	}

	for _, cw := range slices.Concat(filter.ColumnWords, filter.NotColumnWords) {
		if _, ok := searchColumns[cw.Column]; !ok {
			return fmt.Errorf("unknown search column %q", cw.Column)
		}
	}

	return nil
}

// mailboxArgs returns the arguments of mailboxIDs and inMailbox for a mailbox.
func mailboxArgs(id domain.MailboxID) []any {
	return []any{int64(id), int64(id)}
}

// sparseSize is how many messages a set holds, a role's or a mailbox's, up to
// sparseRoleSize, and the range of their IDs when there are fewer.
type sparseSize struct {
	count int
	ids   idRange
}

// sparseSet is a role's or a mailbox's few messages, read once by a query: the range
// of their IDs, and whether they are a mailbox's.
type sparseSet struct {
	ids     idRange
	mailbox bool
}

// getSetSize counts the messages that set, the SQL of roleIDs or mailboxIDs, returns
// with args.
func getSetSize(ctx context.Context, tx *sql.Tx, set string, args []any) (sparseSize, error) {
	var (
		size        sparseSize
		first, last *int64
	)
	// A message in the set through both sources counts once. DISTINCT over UNION ALL
	// keeps each source on its index; a UNION can run as a merge that reads every
	// location in message order.
	err := tx.QueryRowContext(ctx, "SELECT count(*), min(message_rowid), max(message_rowid) FROM (SELECT DISTINCT message_rowid FROM ("+set+") LIMIT ?)",
		append(args, sparseRoleSize)...).Scan(&size.count, &first, &last)
	if err != nil {
		return sparseSize{}, fmt.Errorf("count set messages: %w", err)
	}

	if first != nil && last != nil {
		size.ids = idRange{first: domain.MessageID(*first), last: domain.MessageID(*last)}
	}

	return size, nil
}

// searchQuery builds the SQL of filter. Words to match drive the query from the
// full-text index, else one whole address drives it from its index, else the messages
// themselves; each walks its rows newest first, so the query stops after Limit matches
// that pass the other filters. sparse is filter.MailboxID's mail, or else
// filter.Role's, when the set has few messages: they are read once, and with nothing
// else to drive the query, they drive it. With filter.ThreadIDs, the threads' messages
// drive it instead, and it returns each thread's newest match.
func searchQuery(filter domain.SearchFilter, sparse *sparseSet) (string, []any) {
	var match []string
	for _, word := range filter.Words {
		match = append(match, prefixTerm(word))
	}

	for _, phrase := range filter.Phrases {
		match = append(match, quoteTerm(phrase))
	}

	for _, cw := range filter.ColumnWords {
		match = append(match, columnTerm(cw))
	}

	var exclude []string
	for _, word := range filter.NotWords {
		exclude = append(exclude, prefixTerm(word))
	}

	for _, cw := range filter.NotColumnWords {
		exclude = append(exclude, columnTerm(cw))
	}

	var expr string
	if len(match) > 0 {
		expr = strings.Join(match, " ")
		for _, term := range exclude {
			expr += " NOT " + term
		}
	}

	bounds := searchBounds(filter, sparse)

	var (
		b    strings.Builder
		args []any
	)

	from, to := filter.From, filter.To
	rowid, groupBy, driven := "m.rowid", "", true
	switch {
	case len(filter.ThreadIDs) > 0:
		groupBy = "m.thread_id"
		b.WriteString("SELECT max(m.rowid) AS newest, m.thread_id FROM messages m WHERE m.thread_id IN (" + placeholders(len(filter.ThreadIDs)) + ")")
		for _, id := range filter.ThreadIDs {
			args = append(args, int64(id))
		}

		// The matches are read once, within the bounds; the unary plus keeps the
		// threads' index in charge.
		if expr != "" {
			b.WriteString(" AND +m.rowid IN (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?")
			args = append(args, expr)
			args = writeBounds(&b, args, "rowid", filter, bounds)
			b.WriteString(")")
		}
	case expr != "":
		rowid = "messages_fts.rowid"
		b.WriteString("SELECT messages_fts.rowid, m.thread_id FROM messages_fts JOIN messages m ON m.rowid = messages_fts.rowid WHERE messages_fts MATCH ?")
		args = append(args, expr)
	case len(from) > 0 || len(to) > 0:
		// Without words, one whole address drives the query: its index rows are in
		// message order, so the query stops after Limit messages, however rare the
		// address is.
		rowid, groupBy = "a.message_rowid", "a.message_rowid"
		kinds := fromKinds
		email := ""
		if len(from) > 0 {
			email, from = from[0], from[1:]
		} else {
			kinds = toKinds
			email, to = to[0], to[1:]
		}

		b.WriteString("SELECT a.message_rowid, m.thread_id FROM message_addresses a JOIN messages m ON m.rowid = a.message_rowid WHERE a.email = ? AND a.kind IN (" + kinds + ")")
		args = append(args, strings.ToLower(email))
	default:
		driven = false
		b.WriteString("SELECT m.rowid, m.thread_id FROM messages m WHERE 1")
	}

	if expr == "" && len(exclude) > 0 {
		b.WriteString(" AND m.rowid NOT IN (SELECT rowid FROM messages_fts WHERE messages_fts MATCH ?)")
		args = append(args, strings.Join(exclude, " OR "))
	}

	for _, email := range from {
		b.WriteString(" AND EXISTS (SELECT 1 FROM message_addresses a2 WHERE a2.message_rowid = m.rowid AND a2.kind IN (" + fromKinds + ") AND a2.email = ?)")
		args = append(args, strings.ToLower(email))
	}

	for _, email := range to {
		b.WriteString(" AND EXISTS (SELECT 1 FROM message_addresses a2 WHERE a2.message_rowid = m.rowid AND a2.kind IN (" + toKinds + ") AND a2.email = ?)")
		args = append(args, strings.ToLower(email))
	}

	if filter.HasAttachment {
		b.WriteString(" AND m.has_attachments")
	}

	if filter.Seen != nil {
		b.WriteString(" AND m.seen = ?")
		args = append(args, *filter.Seen)
	}

	if filter.Flagged {
		b.WriteString(" AND m.flagged")
	}

	if filter.DeliveredTo != nil {
		args = writeDeliveredTo(&b, args, *filter.DeliveredTo)
	}

	// The unary plus keeps a driving index in charge: looking up each of the set's IDs
	// in the full-text index would merge a prefix's whole list once per ID.
	plus := ""
	if driven {
		plus = "+"
	}

	switch {
	case filter.MailboxID == nil:
	case sparse != nil && sparse.mailbox:
		b.WriteString(" AND " + plus + "m.rowid IN (" + mailboxIDs + ")")
		args = append(args, mailboxArgs(*filter.MailboxID)...)
	default:
		b.WriteString(" AND " + inMailbox)
		args = append(args, mailboxArgs(*filter.MailboxID)...)
	}

	switch {
	case filter.Role == nil:
	case sparse != nil && !sparse.mailbox:
		b.WriteString(" AND " + plus + "m.rowid IN (" + roleIDs + ")")
		args = append(args, roleArgs(*filter.Role)...)
	default:
		b.WriteString(" AND " + hasRole)
		args = append(args, roleArgs(*filter.Role)...)
	}

	args = writeHidden(&b, args, filter.TrashScope())

	// The receive time decides; the ID range only lets the driving index skip to the
	// seconds that can match.
	if filter.After != nil && bounds.after {
		b.WriteString(" AND m.received_at >= ?")
		args = append(args, filter.After.UnixMilli())
	}

	if filter.Before != nil && bounds.before {
		b.WriteString(" AND m.received_at < ?")
		args = append(args, filter.Before.UnixMilli())
	}

	args = writeBounds(&b, args, rowid, filter, bounds)

	if groupBy != "" {
		b.WriteString(" GROUP BY " + groupBy)
	}

	if len(filter.ThreadIDs) > 0 {
		rowid = "newest"
	}

	b.WriteString(" ORDER BY " + rowid + " DESC LIMIT ?")
	args = append(args, filter.Limit)

	return b.String(), args
}

// writeDeliveredTo writes the condition that the message was received at an address
// filter covers. Each message has at most one such address, read through the primary
// key.
func writeDeliveredTo(b *strings.Builder, args []any, filter domain.DeliveredToFilter) []any {
	var covers []string
	if len(filter.Addresses) > 0 {
		covers = append(covers, "d.email IN ("+placeholders(len(filter.Addresses))+")")
		for _, address := range filter.Addresses {
			args = append(args, strings.ToLower(address))
		}
	}

	if len(filter.Domains) > 0 {
		var domains []string
		for _, d := range filter.Domains {
			domains = append(domains, `d.email LIKE ? ESCAPE '\'`)
			args = append(args, "%@"+escapeLike(strings.ToLower(d)))
		}

		cond := "(" + strings.Join(domains, " OR ") + ")"
		if len(filter.Except) > 0 {
			cond = "(" + cond + " AND d.email NOT IN (" + placeholders(len(filter.Except)) + "))"
			for _, address := range filter.Except {
				args = append(args, strings.ToLower(address))
			}
		}

		covers = append(covers, cond)
	}

	if len(covers) == 0 {
		b.WriteString(" AND 0")

		return args
	}

	b.WriteString(" AND EXISTS (SELECT 1 FROM message_addresses d WHERE d.message_rowid = m.rowid AND d.kind = 'delivered_to' AND (" +
		strings.Join(covers, " OR ") + "))")

	return args
}

// escapeLike escapes the wildcards of LIKE in s, for the escape character \.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

func columnTerm(cw domain.ColumnWord) string {
	return searchColumns[cw.Column] + " : " + prefixTerm(cw.Word)
}

// searchBounds returns the range of IDs filter's dates and sparse set allow. A time no
// ID can hold is before or after all mail.
func searchBounds(filter domain.SearchFilter, sparse *sparseSet) idBounds {
	var bounds idBounds
	if sparse != nil {
		bounds.narrow(sparse.ids.first, sparse.ids.last)
	}

	if filter.After != nil {
		if ids, ok := domain.MessageIDsAt(*filter.After); ok {
			bounds.after = true
			bounds.narrow(ids.First, math.MaxInt64)
		} else if filter.After.After(domain.MaxMessageTime) {
			bounds.empty = true
		}
	}

	if filter.Before != nil {
		if ids, ok := domain.MessageIDsAt(*filter.Before); ok {
			bounds.before = true
			bounds.narrow(math.MinInt64, ids.Last)
		} else if filter.Before.Before(domain.MinMessageTime) {
			bounds.empty = true
		}
	}

	return bounds
}

// writeBounds writes the conditions on rowid that keep it within bounds and filter's
// cursor and since.
func writeBounds(b *strings.Builder, args []any, rowid string, filter domain.SearchFilter, bounds idBounds) []any {
	switch {
	case bounds.empty:
		b.WriteString(" AND 0")
	case bounds.set:
		b.WriteString(" AND " + rowid + " BETWEEN ? AND ?")
		args = append(args, int64(bounds.ids.first), int64(bounds.ids.last))
	}

	if filter.Cursor != nil {
		b.WriteString(" AND " + rowid + " < ?")
		args = append(args, int64(*filter.Cursor))
	}

	if filter.Since != nil {
		b.WriteString(" AND " + rowid + " >= ?")
		args = append(args, int64(*filter.Since))
	}

	return args
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

// idRange holds the IDs from first to last, both included.
type idRange struct {
	first, last domain.MessageID
}

// idBounds is the range of IDs a query can return. after and before are set when the
// filter's dates fall in it.
type idBounds struct {
	ids           idRange
	set           bool
	empty         bool
	after, before bool
}

func (b *idBounds) narrow(first, last domain.MessageID) {
	if !b.set {
		b.ids, b.set = idRange{first: first, last: last}, true

		return
	}

	b.ids.first = max(b.ids.first, first)
	b.ids.last = min(b.ids.last, last)
}

// prefixTerm quotes word for FTS5 and matches it as the start of a word.
func prefixTerm(word string) string {
	return quoteTerm(word) + "*"
}

// quoteTerm quotes text as one FTS5 string, so quotes and operators in it are plain text.
func quoteTerm(text string) string {
	return `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
}

// subjectScanFactor is how many recent matches ListRecentSubjects reads per subject it
// returns, since replies repeat their thread's subject.
const subjectScanFactor = 4

// ListRecentSubjects returns up to limit subjects with a word that starts with word,
// without their reply and forward prefixes, each once, from the newest mail outside the
// trash and the junk mailbox.
func (s *SearchStore) ListRecentSubjects(ctx context.Context, word string, limit int) ([]string, error) {
	subjects := []string{}
	if strings.TrimSpace(word) == "" || limit <= 0 {
		return subjects, nil
	}

	var b strings.Builder
	b.WriteString("SELECT m.subject FROM messages_fts JOIN messages m ON m.rowid = messages_fts.rowid WHERE messages_fts MATCH ?")
	args := []any{columnTerm(domain.ColumnWord{Column: domain.SearchColumnSubject, Word: word})}
	args = writeHidden(&b, args, domain.TrashScopeOutside)
	b.WriteString(" ORDER BY messages_fts.rowid DESC LIMIT ?")
	args = append(args, limit*subjectScanFactor)

	rows, err := s.db.reader.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("list recent subjects: %w", err)
	}
	defer rows.Close()

	seen := map[string]bool{}
	for rows.Next() {
		var subject string
		if err := rows.Scan(&subject); err != nil {
			return nil, fmt.Errorf("scan subject: %w", err)
		}

		subject = domain.BaseSubject(subject)
		key := strings.ToLower(subject)
		if subject == "" || seen[key] || len(subjects) == limit {
			continue
		}

		seen[key] = true
		subjects = append(subjects, subject)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read subjects: %w", err)
	}

	return subjects, nil
}

// CountUnreadThreads returns how many threads have an unread message that filter
// selects. Only its role, mailbox, flagged, delivered-to and anywhere parts count. Unread mail is
// little, so the partial index of unread messages drives the count.
func (s *SearchStore) CountUnreadThreads(ctx context.Context, filter domain.SearchFilter) (int, error) {
	var (
		b    strings.Builder
		args []any
	)
	b.WriteString("SELECT count(DISTINCT m.thread_id) FROM messages m WHERE m.seen = 0")
	if filter.Flagged {
		b.WriteString(" AND m.flagged")
	}

	if filter.DeliveredTo != nil {
		args = writeDeliveredTo(&b, args, *filter.DeliveredTo)
	}

	if filter.Role != nil {
		b.WriteString(" AND " + hasRole)
		args = append(args, roleArgs(*filter.Role)...)
	}

	if filter.MailboxID != nil {
		b.WriteString(" AND " + inMailbox)
		args = append(args, mailboxArgs(*filter.MailboxID)...)
	}

	args = writeHidden(&b, args, filter.TrashScope())

	var n int
	if err := s.db.reader.QueryRowContext(ctx, b.String(), args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count unread threads: %w", err)
	}

	return n, nil
}
