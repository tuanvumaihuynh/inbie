package mail

import (
	"strings"
	"time"
	"unicode"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// queryToken is one term of the search bar: a word, a "quoted phrase", or an
// operator with its value, such as from:lena or subject:"weekly report".
type queryToken struct {
	// raw is the term as typed, without its leading minus.
	raw     string
	negated bool
	// op is the lowercased operator before the colon, empty for a plain term.
	op    string
	value string
	// quoted is set when the value was in quotes, and closed when the quote was closed.
	quoted bool
	closed bool
}

// ParseQuery turns what the person typed in the search bar into a filter. Each word
// matches as the start of a word; a "quoted phrase" matches as written, and a quote not
// closed yet matches as a phrase whose last word is a start. A leading minus excludes a
// word. The operators from:, to:, subject:, filename:, is:, has:, in:, after: and
// before: narrow the search; from: and to: with a whole address match that address
// exactly. Dates are YYYY-MM-DD or YYYY/MM/DD, as days in loc. An operator or value the
// parser does not know is searched as a plain word, and a term with no letter or digit
// is dropped.
func ParseQuery(text string, loc *time.Location) domain.SearchFilter {
	var filter domain.SearchFilter
	for _, tok := range tokenizeQuery(text) {
		if tok.op != "" && applyOperator(&filter, tok, loc) {
			continue
		}

		value := tok.value
		if tok.op != "" {
			value = tok.raw
		}

		if !hasWordChar(value) {
			continue
		}

		switch {
		case tok.negated:
			filter.NotWords = append(filter.NotWords, value)
		case tok.quoted && tok.closed && tok.op == "":
			filter.Phrases = append(filter.Phrases, value)
		default:
			filter.Words = append(filter.Words, value)
		}
	}

	return filter
}

// applyOperator applies an operator term to filter, and reports false when the
// operator or its value is unknown, so the term is searched as a word. A known
// operator with an empty value applies nothing, since the person is still typing it.
func applyOperator(filter *domain.SearchFilter, tok queryToken, loc *time.Location) bool {
	value := tok.value
	lower := strings.ToLower(value)

	switch tok.op {
	case "from", "to", "subject", "filename":
		if !hasWordChar(value) {
			return true
		}

		if (tok.op == "from" || tok.op == "to") && !tok.quoted && isWholeAddress(value) && !tok.negated {
			if tok.op == "from" {
				filter.From = append(filter.From, lower)
			} else {
				filter.To = append(filter.To, lower)
			}

			return true
		}

		cw := domain.ColumnWord{Column: operatorColumns[tok.op], Word: value}
		if tok.negated {
			filter.NotColumnWords = append(filter.NotColumnWords, cw)
		} else {
			filter.ColumnWords = append(filter.ColumnWords, cw)
		}

		return true
	case "is":
		switch {
		case value == "":
			return true
		case lower == "unread":
			filter.Seen = new(tok.negated)
		case lower == "read":
			filter.Seen = new(!tok.negated)
		case (lower == "flagged" || lower == "starred") && !tok.negated:
			filter.Flagged = true
		default:
			return false
		}

		return true
	case "has":
		switch {
		case value == "":
			return true
		case (lower == "attachment" || lower == "attachments") && !tok.negated:
			filter.HasAttachment = true

			return true
		default:
			return false
		}
	case "in":
		if value == "" {
			return true
		}

		if tok.negated {
			return false
		}

		if lower == "anywhere" {
			filter.Role, filter.Anywhere = nil, true

			return true
		}

		role, ok := inRoles[lower]
		if !ok {
			return false
		}

		filter.Role, filter.Anywhere = &role, false

		return true
	case "after", "before":
		if value == "" {
			return true
		}

		if tok.negated {
			return false
		}

		day, ok := parseDay(value, loc)
		if !ok {
			return false
		}

		if tok.op == "after" {
			if filter.After == nil || day.After(*filter.After) {
				filter.After = &day
			}
		} else if filter.Before == nil || day.Before(*filter.Before) {
			filter.Before = &day
		}

		return true
	default:
		return false
	}
}

var operatorColumns = map[string]domain.SearchColumn{
	"from":     domain.SearchColumnFrom,
	"to":       domain.SearchColumnTo,
	"subject":  domain.SearchColumnSubject,
	"filename": domain.SearchColumnAttachments,
}

var inRoles = map[string]domain.MailboxRole{
	"inbox":   domain.MailboxRoleInbox,
	"sent":    domain.MailboxRoleSent,
	"drafts":  domain.MailboxRoleDrafts,
	"draft":   domain.MailboxRoleDrafts,
	"archive": domain.MailboxRoleArchive,
	"trash":   domain.MailboxRoleTrash,
	"junk":    domain.MailboxRoleJunk,
	"spam":    domain.MailboxRoleJunk,
}

var dayLayouts = []string{"2006-1-2", "2006/1/2"}

// parseDay returns the start of the day value names in loc.
func parseDay(value string, loc *time.Location) (time.Time, bool) {
	for _, layout := range dayLayouts {
		if day, err := time.ParseInLocation(layout, value, loc); err == nil {
			return day, true
		}
	}

	return time.Time{}, false
}

// isWholeAddress reports whether value is a complete email address rather than part of
// one still being typed: a local part, an at sign, and a domain whose last label has at
// least two characters.
func isWholeAddress(value string) bool {
	local, domainPart, ok := strings.Cut(value, "@")
	if !ok || local == "" || strings.ContainsAny(domainPart, "@") || strings.ContainsFunc(value, unicode.IsSpace) {
		return false
	}

	dot := strings.LastIndexByte(domainPart, '.')
	if dot <= 0 || strings.HasPrefix(domainPart, ".") || strings.Contains(domainPart, "..") {
		return false
	}

	return len(domainPart)-dot-1 >= 2
}

func hasWordChar(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

// tokenizeQuery splits text into terms at white space outside quotes.
func tokenizeQuery(text string) []queryToken {
	var tokens []queryToken
	runes := []rune(text)
	for i := 0; i < len(runes); {
		if unicode.IsSpace(runes[i]) {
			i++

			continue
		}

		var tok queryToken
		if runes[i] == '-' && i+1 < len(runes) && !unicode.IsSpace(runes[i+1]) {
			tok.negated = true
			i++
		}

		start := i
		if runes[i] == '"' {
			tok.quoted = true
			tok.value, tok.closed, i = readQuoted(runes, i+1)
			tok.raw = string(runes[start:i])
			tokens = append(tokens, tok)

			continue
		}

		for i < len(runes) && !unicode.IsSpace(runes[i]) {
			if runes[i] == ':' && tok.op == "" && isOperatorName(runes[start:i]) {
				tok.op = strings.ToLower(string(runes[start:i]))
				if i+1 < len(runes) && runes[i+1] == '"' {
					tok.quoted = true
					tok.value, tok.closed, i = readQuoted(runes, i+2)
					tok.raw = string(runes[start:i])

					break
				}

				valueStart := i + 1
				i = valueStart
				for i < len(runes) && !unicode.IsSpace(runes[i]) {
					i++
				}

				tok.value = string(runes[valueStart:i])
				tok.raw = string(runes[start:i])

				break
			}

			i++
		}

		if tok.raw == "" {
			tok.raw = string(runes[start:i])
		}

		if tok.op == "" && !tok.quoted {
			tok.value = tok.raw
		}

		tokens = append(tokens, tok)
	}

	return tokens
}

// readQuoted reads a quoted value from runes[i:], just after its opening quote, and
// returns it, whether the closing quote came, and the index after the term.
func readQuoted(runes []rune, i int) (string, bool, int) {
	start := i
	for i < len(runes) && runes[i] != '"' {
		i++
	}

	if i == len(runes) {
		return strings.TrimSpace(string(runes[start:])), false, i
	}

	return strings.TrimSpace(string(runes[start:i])), true, i + 1
}

func isOperatorName(name []rune) bool {
	if len(name) == 0 {
		return false
	}

	for _, r := range name {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			return false
		}
	}

	return true
}
