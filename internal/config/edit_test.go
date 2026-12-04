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
			name:  "set an array",
			data:  "[spaces.work]\ncolor = \"blue\"\naliases = [\n  \"a@x.com\",\n]\n\n[spaces.side]\ncolor = \"red\"\n",
			edits: []config.Edit{config.SetValue{Section: "spaces", ID: "work", Key: "aliases", Value: []string{"a@x.com", "b@x.com"}}},
			want:  "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\", \"b@x.com\"]\n\n[spaces.side]\ncolor = \"red\"\n",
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
