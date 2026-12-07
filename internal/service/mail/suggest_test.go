package mail_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
)

func TestSuggestSearch(t *testing.T) {
	contacts := []domain.Contact{
		{Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
		{Email: "leo@stint.dev"},
	}
	subjects := []string{"Invoice for December", `The "big" invoice`}

	lena := mail.Suggestion{Kind: mail.SuggestionKindContact, Title: "Lena Hoffmann", Detail: "lena@nordicstudio.co"}
	leo := mail.Suggestion{Kind: mail.SuggestionKindContact, Title: "leo@stint.dev", Detail: "leo@stint.dev"}
	with := func(s mail.Suggestion, query string) mail.Suggestion {
		s.Query = query
		return s
	}
	subject := func(title, query string) mail.Suggestion {
		return mail.Suggestion{Kind: mail.SuggestionKindSubject, Title: title, Query: query}
	}
	operator := func(query string) mail.Suggestion {
		return mail.Suggestion{Kind: mail.SuggestionKindOperator, Title: query[len(query)-len(after(query)):], Query: query}
	}

	tests := []struct {
		name     string
		text     string
		want     []mail.Suggestion
		prefixes []string
		words    []string
	}{
		{
			name:     "from: suggests people",
			text:     "invoice from:le",
			want:     []mail.Suggestion{with(lena, "invoice from:lena@nordicstudio.co"), with(leo, "invoice from:leo@stint.dev")},
			prefixes: []string{"le"},
		},
		{
			name:     "to: suggests people",
			text:     "TO:le",
			want:     []mail.Suggestion{with(lena, "to:lena@nordicstudio.co"), with(leo, "to:leo@stint.dev")},
			prefixes: []string{"le"},
		},
		{
			name:     "a quoted value",
			text:     `from:"le`,
			want:     []mail.Suggestion{with(lena, "from:lena@nordicstudio.co"), with(leo, "from:leo@stint.dev")},
			prefixes: []string{"le"},
		},
		{
			name: "an empty from: suggests nothing",
			text: "from:",
			want: []mail.Suggestion{},
		},
		{
			name: "a plain word suggests people and subjects",
			text: "is:unread inv",
			want: []mail.Suggestion{
				with(lena, "is:unread from:lena@nordicstudio.co"),
				with(leo, "is:unread from:leo@stint.dev"),
				subject("Invoice for December", `is:unread subject:"Invoice for December"`),
				subject(`The "big" invoice`, `is:unread subject:"The big invoice"`),
			},
			prefixes: []string{"inv"},
			words:    []string{"inv"},
		},
		{
			name:     "one letter is too short for subjects",
			text:     "i",
			want:     []mail.Suggestion{with(lena, "from:lena@nordicstudio.co"), with(leo, "from:leo@stint.dev")},
			prefixes: []string{"i"},
		},
		{
			name:  "subject: suggests subjects",
			text:  "subject:in",
			want:  []mail.Suggestion{subject("Invoice for December", `subject:"Invoice for December"`), subject(`The "big" invoice`, `subject:"The big invoice"`)},
			words: []string{"in"},
		},
		{
			name:  "a quoted subject still typed",
			text:  `subject:"for dec`,
			want:  []mail.Suggestion{subject("Invoice for December", `subject:"Invoice for December"`), subject(`The "big" invoice`, `subject:"The big invoice"`)},
			words: []string{"for dec"},
		},
		{
			name:     "vietnamese",
			text:     "hóa",
			want:     []mail.Suggestion{with(lena, "from:lena@nordicstudio.co"), with(leo, "from:leo@stint.dev"), subject("Invoice for December", `subject:"Invoice for December"`), subject(`The "big" invoice`, `subject:"The big invoice"`)},
			prefixes: []string{"hóa"},
			words:    []string{"hóa"},
		},
		{
			name: "in: lists the mailboxes",
			text: "invoice in:",
			want: []mail.Suggestion{
				operator("invoice in:inbox"), operator("invoice in:sent"), operator("invoice in:drafts"),
				operator("invoice in:archive"), operator("invoice in:junk"), operator("invoice in:trash"), operator("invoice in:anywhere"),
			},
		},
		{
			name: "in: by its start",
			text: "In:a",
			want: []mail.Suggestion{operator("in:archive"), operator("in:anywhere")},
		},
		{
			name: "is: by its start",
			text: "is:",
			want: []mail.Suggestion{operator("is:unread"), operator("is:read"), operator("is:flagged"), operator("is:starred")},
		},
		{
			name: "has:",
			text: "has:att",
			want: []mail.Suggestion{operator("has:attachment")},
		},
		{
			name: "a complete value",
			text: "is:read",
			want: []mail.Suggestion{},
		},
		{
			name: "an unknown operator",
			text: "label:inv",
			want: []mail.Suggestion{},
		},
		{name: "empty", text: "", want: []mail.Suggestion{}},
		{name: "trailing space", text: "invoice ", want: []mail.Suggestion{}},
		{name: "a negated term", text: "-from:le", want: []mail.Suggestion{}},
		{name: "punctuation only", text: "...", want: []mail.Suggestion{}},
		{name: "invalid utf-8", text: "a \xff\xfe", want: []mail.Suggestion{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			search := &fakeSearchStore{subjects: subjects}
			messages := &fakeMessageStore{contacts: contacts}

			got, err := newService(search, messages, &fakeSyncService{}).SuggestSearch(t.Context(), tt.text)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.prefixes, messages.prefixes)
			assert.Equal(t, tt.words, search.words)
		})
	}
}

// after returns the term after the last space.
func after(query string) string {
	for i := len(query) - 1; i >= 0; i-- {
		if query[i] == ' ' {
			return query[i+1:]
		}
	}

	return query
}

func TestSuggestSearchErrors(t *testing.T) {
	boom := errors.New("disk on fire")

	_, err := newService(&fakeSearchStore{}, &fakeMessageStore{err: boom}, &fakeSyncService{}).SuggestSearch(t.Context(), "from:le")
	require.ErrorIs(t, err, boom)

	_, err = newService(&fakeSearchStore{err: boom}, &fakeMessageStore{}, &fakeSyncService{}).SuggestSearch(t.Context(), "subject:inv")
	require.ErrorIs(t, err, boom)

	_, err = newService(&fakeSearchStore{err: boom}, &fakeMessageStore{}, &fakeSyncService{}).SuggestSearch(t.Context(), "inv")
	require.ErrorIs(t, err, boom)
}
