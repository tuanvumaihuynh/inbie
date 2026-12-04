package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
)

func TestApply(t *testing.T) {
	tests := []struct {
		name  string
		data  string
		edits []config.Edit
		want  string
	}{
		{
			name:  "set an existing value keeps comments",
			data:  "# my spaces\n[spaces.work]\ncolor = \"blue\" # team color\naliases = [\"a@x.com\"]\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "color", Value: "green"}},
			want:  "# my spaces\n[spaces.work]\ncolor = \"green\" # team color\naliases = [\"a@x.com\"]\n",
		},
		{
			name:  "set a one-line array",
			data:  "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"] # mine\n\n[spaces.side]\ncolor = \"red\"\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "b@x.com"}}},
			want:  "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\", \"b@x.com\"] # mine\n\n[spaces.side]\ncolor = \"red\"\n",
		},
		{
			name:  "add to a multi-line array keeps its comments",
			data:  "[spaces.work]\naliases = [\n  \"a@x.com\", # main\n]\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "b@x.com"}}},
			want:  "[spaces.work]\naliases = [\n  \"a@x.com\", # main\n  \"b@x.com\",\n]\n",
		},
		{
			name: "drop from a multi-line array takes its comments along",
			data: "[spaces.work]\naliases = [ # all of them\n" +
				"    # the old one\n    'old@x.com',\n" +
				"    \"a@x.com\" # main\n" +
				"    # more later\n]\ncolor = \"blue\"\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "c@x.com"}}},
			want: "[spaces.work]\naliases = [ # all of them\n" +
				"    \"a@x.com\", # main\n" +
				"    \"c@x.com\",\n" +
				"    # more later\n]\ncolor = \"blue\"\n",
		},
		{
			name:  "set a multi-line array with items sharing lines",
			data:  "[spaces.work]\naliases = [\"a@x.com\", \"b@x.com\", # two\n  \"c@x.com\"]\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"b@x.com", "c@x.com", "d@x.com"}}},
			want:  "[spaces.work]\naliases = [\n  \"b@x.com\", # two\n  \"c@x.com\",\n  \"d@x.com\",\n]\n",
		},
		{
			name:  "set a multi-line array with CRLF line breaks",
			data:  "[spaces.work]\r\naliases = [\r\n  \"a@x.com\", # main\r\n]\r\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "b@x.com"}}},
			want:  "[spaces.work]\r\naliases = [\r\n  \"a@x.com\", # main\r\n  \"b@x.com\",\r\n]\r\n",
		},
		{
			name:  "set a multi-line array with commas at the start of lines",
			data:  "[spaces.work]\naliases = [\n  \"a@x.com\"\n  , \"b@x.com\"\n  ,\n]\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "b@x.com", "c@x.com"}}},
			want:  "[spaces.work]\naliases = [\n  \"a@x.com\",\n  \"b@x.com\",\n  \"c@x.com\",\n]\n",
		},
		{
			name:  "set a multi-line array with a comma line holding a comment",
			data:  "[spaces.work]\naliases = [\n  \"a@x.com\"\n  , # second\n  \"b@x.com\"\n]\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "b@x.com"}}},
			want:  "[spaces.work]\naliases = [\n  \"a@x.com\",\n  # second\n  \"b@x.com\",\n]\n",
		},
		{
			name:  "fill an empty multi-line array keeps its comments",
			data:  "[spaces.work]\naliases = [ # mine\n  # none yet\n]\ncolor = \"blue\"\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com"}}},
			want:  "[spaces.work]\naliases = [ # mine\n  # none yet\n  \"a@x.com\",\n]\ncolor = \"blue\"\n",
		},
		{
			name:  "set a new key after a last line with no line break",
			data:  "[grants.agent] # grant",
			edits: []config.Edit{config.SetValue{Section: "grants", ID: "agent", Key: "otp", Value: true}},
			want:  "[grants.agent] # grant\notp = true\n",
		},
		{
			name:  "set a new key after a last key with no line break",
			data:  "[grants.agent]\nspaces = [\"work\"]",
			edits: []config.Edit{config.SetValue{Section: "grants", ID: "agent", Key: "otp", Value: true}},
			want:  "[grants.agent]\nspaces = [\"work\"]\notp = true\n",
		},
		{
			name:  "set a new key with CRLF line breaks",
			data:  "[grants.agent]\r\nspaces = [\"work\"]\r\n\r\n[grants.other]\r\n",
			edits: []config.Edit{config.SetValue{Section: "grants", ID: "agent", Key: "otp", Value: true}},
			want:  "[grants.agent]\r\nspaces = [\"work\"]\r\notp = true\r\n\r\n[grants.other]\r\n",
		},
		{
			name:  "add a table with CRLF line breaks",
			data:  "[spaces.work]\r\ncolor = \"blue\"",
			edits: []config.Edit{config.AddTable{Section: "splits", ID: "feeds", Values: []config.KeyValue{{Key: "from", Value: []string{"a@b.com"}}}}},
			want:  "[spaces.work]\r\ncolor = \"blue\"\r\n\r\n[splits.feeds]\r\nfrom = [\"a@b.com\"]\r\n",
		},
		{
			name:  "set a new key goes after the last key",
			data:  "[spaces.work]\ncolor = \"blue\"\n\n[spaces.side]\ncolor = \"red\"\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "symbol", Value: "briefcase"}},
			want:  "[spaces.work]\ncolor = \"blue\"\nsymbol = \"briefcase\"\n\n[spaces.side]\ncolor = \"red\"\n",
		},
		{
			name:  "add a table to an empty file",
			data:  "",
			edits: []config.Edit{config.AddTable{Section: "grants", ID: "claude-code", Values: []config.KeyValue{{Key: "spaces", Value: []string{"work"}}, {Key: "otp", Value: false}}}},
			want:  "[grants.claude-code]\nspaces = [\"work\"]\notp = false\n",
		},
		{
			name:  "add a table after others",
			data:  "[spaces.work]\ncolor = \"blue\"",
			edits: []config.Edit{config.AddTable{Section: "splits", ID: "feeds", Values: []config.KeyValue{{Key: "from", Value: []string{"a@b.com"}}}}},
			want:  "[spaces.work]\ncolor = \"blue\"\n\n[splits.feeds]\nfrom = [\"a@b.com\"]\n",
		},
		{
			name:  "remove a middle table with its comment",
			data:  "[spaces.a]\ncolor = \"blue\"\n\n# old side project\n[spaces.b]\ncolor = \"red\"\n\n[spaces.c]\ncolor = \"green\"\n",
			edits: []config.Edit{config.RemoveTable{Section: "spaces", ID: "b"}},
			want:  "[spaces.a]\ncolor = \"blue\"\n\n[spaces.c]\ncolor = \"green\"\n",
		},
		{
			name: "remove the last table keeps the comments after it",
			data: "[splits.feeds]\nfrom = [\"a@b.com\"]\n\n[grants.agent]\nspaces = [\"work\"] # mine\n\n" +
				"# Later: UI settings.\n# [ui]\n# theme = \"system\"\n",
			edits: []config.Edit{config.RemoveTable{Section: "grants", ID: "agent"}},
			want: "[splits.feeds]\nfrom = [\"a@b.com\"]\n\n" +
				"# Later: UI settings.\n# [ui]\n# theme = \"system\"\n",
		},
		{
			name:  "remove a middle table keeps a loose comment after it",
			data:  "[spaces.a]\ncolor = \"blue\"\n\n[spaces.b]\ncolor = \"red\"\n# loose note\n\n[spaces.c]\ncolor = \"green\"\n",
			edits: []config.Edit{config.RemoveTable{Section: "spaces", ID: "b"}},
			want:  "[spaces.a]\ncolor = \"blue\"\n\n# loose note\n\n[spaces.c]\ncolor = \"green\"\n",
		},
		{
			name:  "remove the first table",
			data:  "# first\n[spaces.a]\ncolor = \"blue\"\n\n[spaces.b]\ncolor = \"red\"\n",
			edits: []config.Edit{config.RemoveTable{Section: "spaces", ID: "a"}},
			want:  "[spaces.b]\ncolor = \"red\"\n",
		},
		{
			name:  "remove a table with CRLF line breaks",
			data:  "[spaces.a]\r\ncolor = \"blue\"\r\n\r\n[spaces.b]\r\ncolor = \"red\"\r\n",
			edits: []config.Edit{config.RemoveTable{Section: "spaces", ID: "b"}},
			want:  "[spaces.a]\r\ncolor = \"blue\"\r\n",
		},
		{
			name:  "remove the last key keeps the comments after it",
			data:  "[spaces.work]\ncolor = \"blue\"\nsymbol = \"house\"\n# symbol = \"briefcase\"\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "work", Key: "symbol"}},
			want:  "[spaces.work]\ncolor = \"blue\"\n# symbol = \"briefcase\"\n",
		},
		{
			name:  "remove a table after a multi-line string with a line starting with #",
			data:  "[spaces.a]\nsymbol = \"\"\"\nx\n# kept\"\"\"\n[spaces.b]\ncolor = \"red\"\n",
			edits: []config.Edit{config.RemoveTable{Section: "spaces", ID: "b"}},
			want:  "[spaces.a]\nsymbol = \"\"\"\nx\n# kept\"\"\"\n",
		},
		{
			name:  "remove a key after a multi-line string with a line starting with #",
			data:  "[spaces.a]\nsymbol = \"\"\"\nx\n# kept\"\"\"\ncolor = \"red\"\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "a", Key: "color"}},
			want:  "[spaces.a]\nsymbol = \"\"\"\nx\n# kept\"\"\"\n",
		},
		{
			name:  "remove the last table",
			data:  "[spaces.a]\ncolor = \"blue\"\n\n[spaces.b]\ncolor = \"red\"\n",
			edits: []config.Edit{config.RemoveTable{Section: "spaces", ID: "b"}},
			want:  "[spaces.a]\ncolor = \"blue\"\n",
		},
		{
			name:  "remove a key keeps the other lines",
			data:  "# my spaces\n[spaces.work]\ncolor = \"blue\" # team color\nsymbol = \"briefcase\"\naliases = [\"a@x.com\"]\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "work", Key: "symbol"}},
			want:  "# my spaces\n[spaces.work]\ncolor = \"blue\" # team color\naliases = [\"a@x.com\"]\n",
		},
		{
			name:  "remove a key with its comment and trailing comment",
			data:  "[spaces.work]\ncolor = \"blue\"\n# the icon\nsymbol = \"briefcase\" # for now\n\n[spaces.side]\ncolor = \"red\"\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "work", Key: "symbol"}},
			want:  "[spaces.work]\ncolor = \"blue\"\n\n[spaces.side]\ncolor = \"red\"\n",
		},
		{
			name:  "remove a multi-line array",
			data:  "[spaces.work]\ncolor = \"blue\"\naliases = [\n  \"a@x.com\", # first\n  \"b@x.com\",\n]\nsymbol = \"briefcase\"\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "work", Key: "aliases"}},
			want:  "[spaces.work]\ncolor = \"blue\"\nsymbol = \"briefcase\"\n",
		},
		{
			name:  "remove the last key of the file without a newline",
			data:  "[spaces.work]\ncolor = \"blue\"\nsymbol = \"briefcase\"",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "work", Key: "symbol"}},
			want:  "[spaces.work]\ncolor = \"blue\"\n",
		},
		{
			name:  "remove a key only from its own table",
			data:  "[spaces.a]\ncolor = \"blue\"\n\n[spaces.b]\ncolor = \"red\"\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "b", Key: "color"}},
			want:  "[spaces.a]\ncolor = \"blue\"\n\n[spaces.b]\n",
		},
		{
			name:  "remove a missing key changes nothing",
			data:  "[spaces.work]\ncolor = \"blue\"\n",
			edits: []config.Edit{config.RemoveKey{Section: "spaces", ID: "work", Key: "symbol"}},
			want:  "[spaces.work]\ncolor = \"blue\"\n",
		},
		{
			name:  "escape a string",
			data:  "[spaces.work]\nsymbol = \"x\"\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "symbol", Value: "a \"b\" \\ c"}},
			want:  "[spaces.work]\nsymbol = \"a \\\"b\\\" \\\\ c\"\n",
		},
		{
			name: "edits apply in order",
			data: "",
			edits: []config.Edit{
				config.AddTable{Section: "spaces", ID: "work", Values: []config.KeyValue{{Key: "color", Value: "blue"}}},
				config.SetValue{Section: "spaces", ID: "work", Key: "color", Value: "teal"},
			},
			want: "[spaces.work]\ncolor = \"teal\"\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := config.Apply([]byte(tt.data), tt.edits...)

			require.NoError(t, err)
			require.Equal(t, tt.want, string(got))
		})
	}
}

func TestApplyFailsOnMissingOrDuplicateTable(t *testing.T) {
	data := []byte("[spaces.work]\ncolor = \"blue\"\n")

	_, err := config.Apply(data, config.SetValue{Section: "spaces", ID: "side", Key: "color", Value: "red"})
	require.ErrorIs(t, err, config.ErrTableNotFound)

	_, err = config.Apply(data, config.RemoveTable{Section: "spaces", ID: "side"})
	require.ErrorIs(t, err, config.ErrTableNotFound)

	_, err = config.Apply(data, config.RemoveKey{Section: "spaces", ID: "side", Key: "color"})
	require.ErrorIs(t, err, config.ErrTableNotFound)

	_, err = config.Apply(data, config.AddTable{Section: "spaces", ID: "work"})
	require.ErrorIs(t, err, config.ErrTableExists)
}
