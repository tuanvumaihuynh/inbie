package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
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
	// roleIDs and hasRole take the role twice: a message has a role through a Gmail
	// label or through a mailbox that holds it.
	roleIDs = "SELECT message_rowid FROM message_label_roles WHERE role = ?" +
		" UNION ALL SELECT l.message_rowid FROM mailboxes mb JOIN locations l ON l.account_id = mb.account_id AND l.mailbox_id = mb.id WHERE mb.role = ?"
	hasRole = "(EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = m.rowid AND r.role = ?)" +
		" OR EXISTS (SELECT 1 FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id WHERE l.message_rowid = m.rowid AND mb.role = ?))"
)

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

// SearchMessages returns the IDs of the messages filter selects, newest first, at most
// filter.Limit of them.
func (s *SearchStore) SearchMessages(ctx context.Context, filter domain.SearchFilter) ([]domain.MessageID, error) {
	if err := checkSearchFilter(filter); err != nil {
		return nil, fmt.Errorf("check search filter: %w", err)
	}

	ids := make([]domain.MessageID, 0, filter.Limit)
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		var sparse *idRange
		if filter.Role != nil {
			size, err := getRoleSize(ctx, tx, *filter.Role)
			if err != nil {
				return err
			}

			if size.count == 0 {
				return nil
			}

			if size.count < sparseRoleSize {
				sparse = &size.ids
			}
		}

		query, args := searchQuery(filter, sparse)
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("search messages: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var id domain.MessageID
			if err := rows.Scan(&id); err != nil {
				return fmt.Errorf("scan message id: %w", err)
			}

			ids = append(ids, id)
		}

		if err := rows.Err(); err != nil {
			return fmt.Errorf("read search results: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return ids, nil
}

func checkSearchFilter(filter domain.SearchFilter) error {
	if filter.Limit <= 0 {
		return errors.New("limit must be greater than 0")
	}

	for _, cw := range filter.ColumnWords {
		if _, ok := searchColumns[cw.Column]; !ok {
			return fmt.Errorf("unknown search column %q", cw.Column)
		}
	}

	return nil
}

// roleSize is how many messages have a role, up to sparseRoleSize, and the range of
// their IDs when there are fewer.
type roleSize struct {
	count int
	ids   idRange
}

func getRoleSize(ctx context.Context, tx *sql.Tx, role domain.MailboxRole) (roleSize, error) {
	var (
		size        roleSize
		first, last *int64
	)
	// A message with the role from both sources counts once. DISTINCT over UNION ALL
	// keeps each source on its index; a UNION can run as a merge that reads every
	// location in message order.
	err := tx.QueryRowContext(ctx, "SELECT count(*), min(message_rowid), max(message_rowid) FROM (SELECT DISTINCT message_rowid FROM ("+roleIDs+") LIMIT ?)",
		string(role), string(role), sparseRoleSize).Scan(&size.count, &first, &last)
	if err != nil {
		return roleSize{}, fmt.Errorf("count role messages: %w", err)
	}

	if first != nil && last != nil {
		size.ids = idRange{first: domain.MessageID(*first), last: domain.MessageID(*last)}
	}

	return size, nil
}

// searchQuery builds the SQL of filter. Words to match drive the query from the
// full-text index, else one whole address drives it from its index, else the messages
// themselves; each walks its rows newest first, so the query stops after Limit matches
// that pass the other filters. sparseRole is the range of IDs of filter.Role's mail when
// that role has few messages: they are read once, and with nothing else to drive the
// query, they drive it.
func searchQuery(filter domain.SearchFilter, sparseRole *idRange) (string, []any) {
	var match []string
	for _, word := range filter.Words {
		match = append(match, prefixTerm(word))
	}

	for _, phrase := range filter.Phrases {
		match = append(match, quoteTerm(phrase))
	}

	for _, cw := range filter.ColumnWords {
		match = append(match, searchColumns[cw.Column]+" : "+prefixTerm(cw.Word))
	}

	var exclude []string
	for _, word := range filter.NotWords {
		exclude = append(exclude, prefixTerm(word))
	}

	var (
		b    strings.Builder
		args []any
	)

	from, to := filter.From, filter.To
	rowid, groupBy, driven := "m.rowid", false, true
	switch {
	case len(match) > 0:
		rowid = "messages_fts.rowid"
		expr := strings.Join(match, " ")
		for _, term := range exclude {
			expr += " NOT " + term
		}

		b.WriteString("SELECT messages_fts.rowid FROM messages_fts JOIN messages m ON m.rowid = messages_fts.rowid WHERE messages_fts MATCH ?")
		args = append(args, expr)
	case len(from) > 0 || len(to) > 0:
		// Without words, one whole address drives the query: its index rows are in
		// message order, so the query stops after Limit messages, however rare the
		// address is.
		rowid, groupBy = "a.message_rowid", true
		kinds := fromKinds
		email := ""
		if len(from) > 0 {
			email, from = from[0], from[1:]
		} else {
			kinds = toKinds
			email, to = to[0], to[1:]
		}

		b.WriteString("SELECT a.message_rowid FROM message_addresses a JOIN messages m ON m.rowid = a.message_rowid WHERE a.email = ? AND a.kind IN (" + kinds + ")")
		args = append(args, strings.ToLower(email))
	default:
		driven = false
		b.WriteString("SELECT m.rowid FROM messages m WHERE 1")
	}

	if len(match) == 0 && len(exclude) > 0 {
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

	var bounds idBounds
	switch {
	case filter.Role == nil:
	case sparseRole != nil:
		// The unary plus keeps a driving index in charge: looking up each of the
		// role's IDs in the full-text index would merge a prefix's whole list once
		// per ID.
		if driven {
			b.WriteString(" AND +m.rowid IN (" + roleIDs + ")")
		} else {
			b.WriteString(" AND m.rowid IN (" + roleIDs + ")")
		}

		args = append(args, string(*filter.Role), string(*filter.Role))
		bounds.narrow(sparseRole.first, sparseRole.last)
	default:
		b.WriteString(" AND " + hasRole)
		args = append(args, string(*filter.Role), string(*filter.Role))
	}

	if !filter.Anywhere && (filter.Role == nil || *filter.Role != domain.MailboxRoleTrash) {
		b.WriteString(" AND NOT " + hasRole)
		args = append(args, string(domain.MailboxRoleTrash), string(domain.MailboxRoleTrash))
	}

	// The receive time decides; the ID range only lets the driving index skip to the
	// seconds that can match. A time no ID can hold is before or after all mail.
	if filter.After != nil {
		if ids, ok := domain.MessageIDsAt(*filter.After); ok {
			b.WriteString(" AND m.received_at >= ?")
			args = append(args, filter.After.UnixMilli())
			bounds.narrow(ids.First, math.MaxInt64)
		} else if filter.After.After(domain.MaxMessageTime) {
			bounds.empty = true
		}
	}

	if filter.Before != nil {
		if ids, ok := domain.MessageIDsAt(*filter.Before); ok {
			b.WriteString(" AND m.received_at < ?")
			args = append(args, filter.Before.UnixMilli())
			bounds.narrow(math.MinInt64, ids.Last)
		} else if filter.Before.Before(domain.MinMessageTime) {
			bounds.empty = true
		}
	}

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

	if groupBy {
		b.WriteString(" GROUP BY a.message_rowid")
	}

	b.WriteString(" ORDER BY " + rowid + " DESC LIMIT ?")
	args = append(args, filter.Limit)

	return b.String(), args
}

// idRange holds the IDs from first to last, both included.
type idRange struct {
	first, last domain.MessageID
}

// idBounds is the range of IDs a query can return.
type idBounds struct {
	ids   idRange
	set   bool
	empty bool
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
