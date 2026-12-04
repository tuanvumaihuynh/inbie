package sqlite

import (
	"context"
	"errors"
	"fmt"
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
	// hasRole takes the role twice: a message has a role through a Gmail label or
	// through a mailbox that holds it.
	hasRole = "(EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = m.rowid AND r.role = ?)" +
		" OR EXISTS (SELECT 1 FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id WHERE l.message_rowid = m.rowid AND mb.role = ?))"
)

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
	query, args, err := searchQuery(filter)
	if err != nil {
		return nil, fmt.Errorf("build search query: %w", err)
	}

	rows, err := s.db.reader.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search messages: %w", err)
	}
	defer rows.Close()

	ids := make([]domain.MessageID, 0, filter.Limit)
	for rows.Next() {
		var id domain.MessageID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan message id: %w", err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read search results: %w", err)
	}

	return ids, nil
}

// searchQuery builds the SQL of filter. With words to match, the full-text index drives
// the query and walks its rows newest first, so the query stops after Limit matches
// that pass the other filters.
func searchQuery(filter domain.SearchFilter) (string, []any, error) {
	if filter.Limit <= 0 {
		return "", nil, errors.New("limit must be greater than 0")
	}

	var match []string
	for _, word := range filter.Words {
		match = append(match, prefixTerm(word))
	}

	for _, phrase := range filter.Phrases {
		match = append(match, quoteTerm(phrase))
	}

	for _, cw := range filter.ColumnWords {
		column, ok := searchColumns[cw.Column]
		if !ok {
			return "", nil, fmt.Errorf("unknown search column %q", cw.Column)
		}

		match = append(match, column+" : "+prefixTerm(cw.Word))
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
	rowid, groupBy := "m.rowid", false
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

	if filter.Role != nil {
		b.WriteString(" AND " + hasRole)
		args = append(args, string(*filter.Role), string(*filter.Role))
	}

	if !filter.Anywhere && (filter.Role == nil || *filter.Role != domain.MailboxRoleTrash) {
		b.WriteString(" AND NOT " + hasRole)
		args = append(args, string(domain.MailboxRoleTrash), string(domain.MailboxRoleTrash))
	}

	if filter.After != nil {
		b.WriteString(" AND " + rowid + " >= ?")
		args = append(args, int64(domain.FirstMessageID(*filter.After)))
	}

	if filter.Before != nil {
		b.WriteString(" AND " + rowid + " < ?")
		args = append(args, int64(domain.FirstMessageID(*filter.Before)))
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

	return b.String(), args, nil
}

// prefixTerm quotes word for FTS5 and matches it as the start of a word.
func prefixTerm(word string) string {
	return quoteTerm(word) + "*"
}

// quoteTerm quotes text as one FTS5 string, so quotes and operators in it are plain text.
func quoteTerm(text string) string {
	return `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
}
