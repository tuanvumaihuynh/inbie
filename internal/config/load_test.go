package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
)

const sample = `# Work mail from both product domains.
[spaces.work]
color = "blue"
symbol = "briefcase"
aliases = ["hello@app1.com", "billing@app1.com"]

[splits.feeds]
from = ["*@substack.com", "noreply@*"]

[grants.claude-code]
spaces = ["work"]
otp = false
`

func TestLoadReadsEverySection(t *testing.T) {
	cfg, problems := config.Load([]byte(sample))

	require.Empty(t, problems)
	require.Equal(t, config.Config{
		Spaces: map[string]config.Space{
			"work": {Color: "blue", Symbol: "briefcase", Aliases: []string{"hello@app1.com", "billing@app1.com"}},
		},
		Splits: map[string]config.Split{
			"feeds": {From: []string{"*@substack.com", "noreply@*"}},
		},
		Grants: map[string]config.Grant{
			"claude-code": {Spaces: []string{"work"}},
		},
	}, cfg)
}

func TestLoadEmptyIsEmptyConfig(t *testing.T) {
	cfg, problems := config.Load(nil)

	require.Empty(t, problems)
	require.Equal(t, config.Config{}, cfg)
}

func TestLoadReportsProblemsWithLines(t *testing.T) {
	tests := []struct {
		name string
		data string
		want []config.Problem
	}{
		{
			name: "syntax error",
			data: "[spaces.work]\ncolor = \n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 9, Message: "unexpected character U+000A at start of value"}},
		},
		{
			name: "unknown key",
			data: "[spaces.work]\ncolour = \"blue\"\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 1, Message: "unknown key spaces.work.colour"}},
		},
		{
			name: "bad color and missing aliases",
			data: "[spaces.work]\ncolor = \"mauve\"\n",
			want: []config.Problem{
				{Severity: config.SeverityError, Line: 2, Column: 1, Message: `space "work": color must be one of blue, purple, pink, red, orange, yellow, green, teal, indigo, gray`},
				{Severity: config.SeverityError, Line: 1, Column: 9, Message: `space "work": aliases must list at least one address`},
			},
		},
		{
			name: "alias in two spaces",
			data: "[spaces.a]\ncolor = \"blue\"\naliases = [\"x@y.com\"]\n\n[spaces.b]\ncolor = \"red\"\naliases = [\"x@y.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 7, Column: 1, Message: `space "b": x@y.com is already in space "a"`}},
		},
		{
			name: "grant names a missing space",
			data: "[grants.agent]\nspaces = [\"work\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 1, Message: `grant "agent": there is no space "work"`}},
		},
		{
			name: "key in another case",
			data: "[spaces.work]\ncolor = \"blue\"\nSymbol = \"house\"\naliases = [\"a@x.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 3, Column: 1, Message: `write "symbol", not "Symbol"`}},
		},
		{
			name: "section in another case",
			data: "[Splits.feeds]\nfrom = [\"a@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 1, Column: 2, Message: `write "splits", not "Splits"`}},
		},
		{
			name: "key in another case in an inline table",
			data: "[splits]\nfeeds = { From = [\"a@b.com\"] }\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 11, Message: `write "from", not "From"`}},
		},
		{
			name: "dotted key in another case",
			data: "splits.feeds.FROM = [\"a@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 1, Column: 14, Message: `write "from", not "FROM"`}},
		},
		{
			name: "bad id",
			data: "[splits.Feeds]\nfrom = [\"a@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 1, Column: 9, Message: `split "Feeds": an ID is lowercase letters, digits, and dashes`}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, problems := config.Load([]byte(tt.data))

			require.Equal(t, tt.want, problems)
			require.True(t, config.HasError(problems))
		})
	}
}
