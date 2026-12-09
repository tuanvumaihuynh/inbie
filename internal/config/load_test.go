package config_test

import (
	"testing"
	"time"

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
			"work": {ID: "work", Color: "blue", Symbol: "briefcase", Aliases: []string{"hello@app1.com", "billing@app1.com"}},
		},
		Splits: map[string]config.Split{
			"feeds": {ID: "feeds", From: []string{"*@substack.com", "noreply@*"}},
		},
		Grants: map[string]config.Grant{
			"claude-code": {ID: "claude-code", Spaces: []string{"work"}},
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
			name: "an ID is not a key",
			data: "[splits.feeds]\nid = \"other\"\nfrom = [\"a@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 1, Message: "unknown key splits.feeds.id"}},
		},
		{
			name: "bad color",
			data: "[spaces.work]\ncolor = \"mauve\"\n",
			want: []config.Problem{
				{Severity: config.SeverityError, Line: 2, Column: 1, Message: `space "work": color must be one of blue, purple, pink, red, orange, yellow, green, teal, indigo, gray`},
			},
		},
		{
			name: "alias in two spaces",
			data: "[spaces.a]\ncolor = \"blue\"\naliases = [\"x@y.com\"]\n\n[spaces.b]\ncolor = \"red\"\naliases = [\"x@y.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 7, Column: 1, Message: `space "b": x@y.com is already in space "a"`}},
		},
		{
			name: "alias in two spaces in another case",
			data: "[spaces.a]\ncolor = \"blue\"\naliases = [\"*@Y.com\"]\n\n[spaces.b]\ncolor = \"red\"\naliases = [\"*@y.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 7, Column: 1, Message: `space "b": *@y.com is already in space "a"`}},
		},
		{
			name: "aliases that are neither an address nor *@domain",
			data: "[spaces.a]\ncolor = \"blue\"\naliases = [\"x\", \"*@\", \"*@*.com\", \"*@y\", \"*@-y.com\", \"*x@y.com\", \"x@*\", \"*\", \"x @y.com\"]\n",
			want: []config.Problem{
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "x" is not an address`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "*@" must be *@ followed by a domain, such as *@example.com`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "*@*.com" must be *@ followed by a domain, such as *@example.com`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "*@y" must be *@ followed by a domain, such as *@example.com`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "*@-y.com" must be *@ followed by a domain, such as *@example.com`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "*x@y.com" has a * that is not at the start of *@domain; write an address or *@domain`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "x@*" has a * that is not at the start of *@domain; write an address or *@domain`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "*" has a * that is not at the start of *@domain; write an address or *@domain`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: `space "a": "x @y.com" is not an address`},
			},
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
			name: "key in another case under a section in another case",
			data: "[SPACES.work]\nCOLOR = \"blue\"\naliases = [\"a@x.com\"]\n",
			want: []config.Problem{
				{Severity: config.SeverityError, Line: 1, Column: 2, Message: `write "spaces", not "SPACES"`},
				{Severity: config.SeverityError, Line: 2, Column: 1, Message: `write "color", not "COLOR"`},
			},
		},
		{
			name: "key in another case beside an unknown key",
			data: "[spaces.work]\nColor = \"blue\"\ncolour = \"red\"\n",
			want: []config.Problem{
				{Severity: config.SeverityError, Line: 2, Column: 1, Message: `write "color", not "Color"`},
				{Severity: config.SeverityError, Line: 3, Column: 1, Message: "unknown key spaces.work.colour"},
			},
		},
		{
			name: "key set twice",
			data: "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\ncolor = \"red\"\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 4, Column: 1, Message: `space "work": color is set twice`}},
		},
		{
			name: "table defined twice",
			data: "[spaces.work]\ncolor = \"blue\"\n\n[spaces.work]\naliases = [\"a@x.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 4, Column: 9, Message: "[spaces.work] is defined twice"}},
		},
		{
			name: "list set twice",
			data: "[splits.feeds]\nfrom = [\"a@b.com\"]\nfrom = [\"b@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 3, Column: 1, Message: `split "feeds": from is set twice`}},
		},
		{
			name: "wrong type before a key set twice",
			data: "[spaces.work]\ncolor = false\naliases = [\"a@x.com\"]\n\n[splits.feeds]\nfrom = [\"a@b.com\"]\nfrom = [\"b@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 9, Message: `space "work": color must be a string`}},
		},
		{
			name: "dotted key conflict before a key set twice",
			data: "splits.feeds.from = [\"a@b.com\"]\nsplits.feeds.from.extra = 1\n\n[splits.news]\nfrom = [\"a@b.com\"]\nfrom = [\"b@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 1, Message: "key from is already defined"}},
		},
		{
			name: "quoted table name defined twice",
			data: "[splits.\"as a value\"]\nfrom = [\"a@b.com\"]\n\n[splits.\"as a value\"]\nfrom = [\"b@b.com\"]\n",
			want: []config.Problem{
				{Severity: config.SeverityError, Line: 4, Column: 9, Message: `[splits."as a value"] is defined twice`},
				{Severity: config.SeverityError, Line: 5, Column: 1, Message: `split "as a value": from is set twice`},
			},
		},
		{
			name: "section set as a value and a table",
			data: "splits = { feeds = { from = [\"a@b.com\"] } }\n[splits.news]\nfrom = [\"b@b.com\"]\n",
			want: []config.Problem{{Severity: config.SeverityError, Line: 2, Column: 2, Message: "key splits already exists as a value"}},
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

func TestLoadReportsWrongTypesInTheFilesTerms(t *testing.T) {
	tests := []struct {
		name string
		data string
		want config.Problem
	}{
		{
			name: "space color",
			data: "[spaces.work]\ncolor = 1\n",
			want: config.Problem{Line: 2, Column: 9, Message: `space "work": color must be a string`},
		},
		{
			name: "space symbol",
			data: "[spaces.work]\nsymbol = true\n",
			want: config.Problem{Line: 2, Column: 10, Message: `space "work": symbol must be a string`},
		},
		{
			name: "space aliases not a list",
			data: "[spaces.work]\naliases = \"a@x.com\"\n",
			want: config.Problem{Line: 2, Column: 11, Message: `space "work": aliases must be a list of strings`},
		},
		{
			name: "space aliases with a number",
			data: "[spaces.work]\naliases = [1]\n",
			want: config.Problem{Line: 2, Column: 12, Message: `space "work": aliases must be a list of strings`},
		},
		{
			name: "split from",
			data: "[splits.feeds]\nfrom = { a = 1 }\n",
			want: config.Problem{Line: 2, Column: 8, Message: `split "feeds": from must be a list of strings`},
		},
		{
			name: "grant spaces",
			data: "[grants.agent]\nspaces = 1979-05-27\n",
			want: config.Problem{Line: 2, Column: 10, Message: `grant "agent": spaces must be a list of strings`},
		},
		{
			name: "grant otp",
			data: "[grants.agent]\notp = \"yes\"\n",
			want: config.Problem{Line: 2, Column: 7, Message: `grant "agent": otp must be true or false`},
		},
		{
			name: "grant otp in another case",
			data: "[grants.agent]\nOTP = 1\n",
			want: config.Problem{Line: 2, Column: 7, Message: `grant "agent": otp must be true or false`},
		},
		{
			name: "rule",
			data: "[spaces]\nwork = 1\n",
			want: config.Problem{Line: 2, Column: 8, Message: `space "work" must be a table`},
		},
		{
			name: "section",
			data: "splits = 1\n",
			want: config.Problem{Line: 1, Column: 10, Message: "splits must be a table"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, problems := config.Load([]byte(tt.data))

			tt.want.Severity = config.SeverityError
			require.Contains(t, problems, tt.want)
			for _, p := range problems {
				require.NotContains(t, p.Message, "config.")
				require.NotContains(t, p.Message, "struct")
				require.NotContains(t, p.Message, "TOML")
			}
		})
	}
}

func TestLoadSendDelay(t *testing.T) {
	cfg, problems := config.Load([]byte("send_delay = 5\n\n[spaces.work]\ncolor = \"blue\"\naliases = [\"a@b.co\"]\n"))
	require.Empty(t, problems)
	require.Equal(t, 5*time.Second, cfg.SendDelayOrDefault())

	cfg, problems = config.Load(nil)
	require.Empty(t, problems)
	require.Equal(t, 10*time.Second, cfg.SendDelayOrDefault())

	_, problems = config.Load([]byte("send_delay = 90\n"))
	require.Equal(t, []config.Problem{{Severity: config.SeverityError, Line: 1, Column: 1, Message: "send_delay must be between 0 and 60 seconds"}}, problems)

	_, problems = config.Load([]byte("send_delay = \"10s\"\n"))
	require.Len(t, problems, 1)
	require.Equal(t, "send_delay must be a whole number of seconds", problems[0].Message)
}

func TestLoadAcceptsDomainAliases(t *testing.T) {
	cfg, problems := config.Load([]byte("[spaces.work]\ncolor = \"blue\"\naliases = [\"hello@app1.com\", \"*@App2.co.uk\", \"*@my-app.dev\"]\n"))

	require.Empty(t, problems)
	require.Equal(t, []string{"hello@app1.com", "*@App2.co.uk", "*@my-app.dev"}, cfg.Spaces["work"].Aliases)
}

func TestLoadChecksNesting(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{
			name: "a space without aliases holding spaces",
			data: "[spaces.runcoil]\ncolor = \"blue\"\n\n[spaces.dev]\ncolor = \"green\"\naliases = [\"dev@runcoil.com\"]\nparent = \"runcoil\"\n",
		},
		{
			name: "a top-level space without aliases or inner spaces",
			data: "[spaces.runcoil]\ncolor = \"blue\"\n",
		},
		{
			name: "an inner space without aliases",
			data: "[spaces.runcoil]\ncolor = \"blue\"\n\n[spaces.dev]\ncolor = \"green\"\nparent = \"runcoil\"\n",
			want: `space "dev": aliases must list at least one address`,
		},
		{
			name: "a missing parent",
			data: "[spaces.dev]\ncolor = \"green\"\naliases = [\"dev@runcoil.com\"]\nparent = \"runcoil\"\n",
			want: `space "dev": there is no space "runcoil" to be inside`,
		},
		{
			name: "inside itself",
			data: "[spaces.dev]\ncolor = \"green\"\naliases = [\"dev@runcoil.com\"]\nparent = \"dev\"\n",
			want: `space "dev": a space cannot be inside itself`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, problems := config.Load([]byte(tt.data))
			if tt.want == "" {
				require.Empty(t, problems)
				return
			}

			require.Len(t, problems, 1)
			require.Equal(t, tt.want, problems[0].Message)
		})
	}
}

func TestLoadAllowsOneLevelOfNesting(t *testing.T) {
	data := "[spaces.acme]\ncolor = \"blue\"\naliases = [\"*@acme.com\"]\n\n" +
		"[spaces.runcoil]\ncolor = \"blue\"\naliases = [\"*@runcoil.com\"]\nparent = \"acme\"\n\n" +
		"[spaces.dev]\ncolor = \"green\"\naliases = [\"dev@runcoil.com\"]\nparent = \"runcoil\"\n"

	_, problems := config.Load([]byte(data))
	require.Equal(t, []config.Problem{
		{Severity: config.SeverityError, Line: 13, Column: 1, Message: `space "dev": space "runcoil" is inside another space; a space can be inside only a top-level space`},
		{Severity: config.SeverityError, Line: 8, Column: 1, Message: `space "runcoil": it holds "dev", so it cannot be inside another space`},
	}, problems)
}
