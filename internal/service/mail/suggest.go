package mail

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The number of suggestions of each kind.
const (
	maxContactSuggestions  = 5
	maxSubjectSuggestions  = 3
	minSubjectPrefixLength = 2
)

// SuggestionKind is what a suggestion completes.
type SuggestionKind int

// The kinds of suggestions.
const (
	SuggestionKindContact SuggestionKind = iota + 1
	SuggestionKindSubject
	SuggestionKindOperator
)

// Suggestion completes the term being typed in the search bar. Query is the whole
// search bar text once the suggestion is picked. Title is what the suggestion shows,
// and Detail the address under a contact's name.
type Suggestion struct {
	Kind   SuggestionKind
	Query  string
	Title  string
	Detail string
}

// operatorValues are the values of the operators that take one from a short list.
var operatorValues = map[string][]string{
	"in":  {"inbox", "sent", "drafts", "archive", "junk", "trash", "anywhere"},
	"is":  {"unread", "read", "flagged", "starred"},
	"has": {"attachment"},
}

// SuggestSearch suggests ways to complete the last term of text, the search bar's
// text: people for from:, to: and a plain word, by the start of their address and the
// most used first; recent subjects for subject: and a plain word; and the values of in:,
// is: and has:. Text that ends in white space or a negated term gets none.
func (s *Service) SuggestSearch(ctx context.Context, text string) ([]Suggestion, error) {
	head, term := lastTerm(text)
	if term == "" || strings.HasPrefix(term, "-") {
		return []Suggestion{}, nil
	}

	op, value, hasOp := strings.Cut(term, ":")
	if !hasOp || !isOperatorName([]rune(op)) {
		op, value = "", term
	}

	op = strings.ToLower(op)
	value = strings.Trim(value, `"`)

	switch op {
	case "":
		if !hasWordChar(value) {
			return []Suggestion{}, nil
		}

		suggestions, err := s.suggestContacts(ctx, head, "from", value)
		if err != nil {
			return nil, err
		}

		subjects, err := s.suggestSubjects(ctx, head, value)
		if err != nil {
			return nil, err
		}

		return append(suggestions, subjects...), nil
	case "from", "to":
		return s.suggestContacts(ctx, head, op, value)
	case "subject":
		return s.suggestSubjects(ctx, head, value)
	default:
		return suggestOperatorValues(head, op, value), nil
	}
}

func (s *Service) suggestContacts(ctx context.Context, head, op, prefix string) ([]Suggestion, error) {
	suggestions := []Suggestion{}
	if strings.TrimSpace(prefix) == "" {
		return suggestions, nil
	}

	contacts, err := s.messageStore.ListContactsByPrefix(ctx, prefix, maxContactSuggestions)
	if err != nil {
		return nil, fmt.Errorf("list contacts by prefix: %w", err)
	}

	for _, c := range contacts {
		title := c.Name
		if title == "" {
			title = c.Email
		}

		suggestions = append(suggestions, Suggestion{
			Kind:   SuggestionKindContact,
			Query:  head + op + ":" + c.Email,
			Title:  title,
			Detail: c.Email,
		})
	}

	return suggestions, nil
}

func (s *Service) suggestSubjects(ctx context.Context, head, word string) ([]Suggestion, error) {
	suggestions := []Suggestion{}
	if utf8.RuneCountInString(word) < minSubjectPrefixLength || !hasWordChar(word) {
		return suggestions, nil
	}

	subjects, err := s.searchStore.ListRecentSubjects(ctx, word, maxSubjectSuggestions)
	if err != nil {
		return nil, fmt.Errorf("list recent subjects: %w", err)
	}

	for _, subject := range subjects {
		suggestions = append(suggestions, Suggestion{
			Kind:  SuggestionKindSubject,
			Query: head + `subject:"` + strings.ReplaceAll(subject, `"`, "") + `"`,
			Title: subject,
		})
	}

	return suggestions, nil
}

func suggestOperatorValues(head, op, prefix string) []Suggestion {
	suggestions := []Suggestion{}
	prefix = strings.ToLower(prefix)
	for _, value := range operatorValues[op] {
		if strings.HasPrefix(value, prefix) && value != prefix {
			suggestions = append(suggestions, Suggestion{
				Kind:  SuggestionKindOperator,
				Query: head + op + ":" + value,
				Title: op + ":" + value,
			})
		}
	}

	return suggestions
}

// lastTerm splits text before its last term, at white space outside quotes, and
// returns the text before the term and the term. The term is empty when text ends in
// white space.
func lastTerm(text string) (string, string) {
	start, quoted := 0, false
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		i += size
		switch {
		case r == '"':
			quoted = !quoted
		case unicode.IsSpace(r) && !quoted:
			start = i
		}
	}

	return text[:start], text[start:]
}
