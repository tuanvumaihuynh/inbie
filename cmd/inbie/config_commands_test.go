package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/api"
	"github.com/tuanvumaihuynh/inbie/internal/config"
)

const (
	cliTestTimeout = 5 * time.Second
	workSpace      = "# Work mail.\n[spaces.work]\ncolor = \"blue\" # team color\nsymbol = \"briefcase\"\naliases = [\"a@x.com\"]\n"
	feedsSplit     = "[splits.feeds]\nfrom = [\"*@example.com\"]\n"
	agentGrant     = "[grants.agent]\nspaces = [\"work\"]\notp = true\n"
)

func TestConfigCommands(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		initial string
		stdout  string
		stderr  string
		json    bool
		updated *string
	}{
		{name: "empty spaces", args: []string{"spaces"}, stdout: "ID  COLOR  SYMBOL  ALIASES\n"},
		{name: "empty splits", args: []string{"splits"}, stdout: "ID  FROM\n"},
		{name: "empty grants", args: []string{"grants"}, stdout: "ID  SPACES  OTP\n"},
		{name: "spaces", args: []string{"spaces"}, initial: workSpace, stdout: "ID    COLOR  SYMBOL     ALIASES\nwork  blue   briefcase  a@x.com\n"},
		{name: "splits", args: []string{"splits"}, initial: feedsSplit, stdout: "ID     FROM\nfeeds  *@example.com\n"},
		{name: "grants", args: []string{"grants"}, initial: workSpace + "\n" + agentGrant, stdout: "ID     SPACES  OTP\nagent  work    true\n"},
		{name: "empty JSON list", args: []string{"spaces", "--json"}},
		{name: "spaces JSON", args: []string{"spaces", "--json"}, initial: workSpace, json: true, stdout: `{"id":"work","color":"blue","symbol":"briefcase","aliases":["a@x.com"]}`},
		{name: "splits JSON", args: []string{"splits", "--json"}, initial: feedsSplit, json: true, stdout: `{"id":"feeds","from":["*@example.com"]}`},
		{name: "grants JSON", args: []string{"grants", "--json"}, initial: workSpace + "\n" + agentGrant, json: true, stdout: `{"id":"agent","spaces":["work"],"otp":true}`},
		{
			name: "new space", args: []string{"spaces", "set", "home", "--color", "teal", "--symbol", "house", "--alias", "b@x.com", "--alias", "c@x.com"},
			initial: workSpace, updated: new(workSpace + "\n[spaces.home]\ncolor = \"teal\"\nsymbol = \"house\"\naliases = [\"b@x.com\", \"c@x.com\"]\n"),
		},
		{
			name: "replace space", args: []string{"spaces", "set", "work", "--color", "green", "--alias", "a@x.com"}, initial: workSpace,
			updated: new("# Work mail.\n[spaces.work]\ncolor = \"green\" # team color\naliases = [\"a@x.com\"]\n"),
		},
		{
			name: "new split", args: []string{"splits", "set", "feeds", "--from", "*@example.com", "--from", "noreply@*"},
			updated: new("[splits.feeds]\nfrom = [\"*@example.com\", \"noreply@*\"]\n"),
		},
		{
			name: "replace split", args: []string{"splits", "set", "feeds", "--from", "noreply@*"},
			initial: "# Feed mail.\n" + feedsSplit, updated: new("# Feed mail.\n[splits.feeds]\nfrom = [\"noreply@*\"]\n"),
		},
		{
			name: "new grant", args: []string{"grants", "set", "agent", "--space", "work", "--space", "home", "--otp"},
			initial: workSpace + "\n[spaces.home]\ncolor = \"teal\"\naliases = [\"b@x.com\"]\n",
			updated: new(workSpace + "\n[spaces.home]\ncolor = \"teal\"\naliases = [\"b@x.com\"]\n\n[grants.agent]\nspaces = [\"work\", \"home\"]\notp = true\n"),
		},
		{
			name: "replace grant", args: []string{"grants", "set", "agent"}, initial: workSpace + "\n# Agent access.\n" + agentGrant,
			updated: new(workSpace + "\n# Agent access.\n[grants.agent]\n"),
		},
		{name: "remove space", args: []string{"spaces", "rm", "work"}, initial: workSpace, updated: new("")},
		{name: "remove split", args: []string{"splits", "rm", "feeds"}, initial: feedsSplit, updated: new("")},
		{name: "remove grant", args: []string{"grants", "rm", "agent"}, initial: workSpace + "\n" + agentGrant, updated: new(workSpace)},
		{name: "missing space", args: []string{"spaces", "rm", "gone"}, stderr: "no space \"gone\"\n"},
		{name: "missing split", args: []string{"splits", "rm", "gone"}, stderr: "no split \"gone\"\n"},
		{name: "missing grant", args: []string{"grants", "rm", "gone"}, stderr: "no grant \"gone\"\n"},
		{
			name: "invalid color", args: []string{"spaces", "set", "work", "--color", "mauve"}, initial: workSpace,
			stderr: "config has errors: 3:1: error: space \"work\": color must be one of",
		},
		{
			name: "inline space", args: []string{"spaces", "rm", "work"}, initial: "spaces.work = { color = \"blue\" }\n",
			stderr: "space \"work\" is written as dotted keys or an inline table at line 1; edit it in the file\n",
		},
		{name: "missing from flag", args: []string{"splits", "set", "feeds"}, stderr: `required flag(s) "from" not set`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			socketPath, configPath := startCLICore(t, tt.initial)

			stdout, stderr, code := runCLI(t, socketPath, tt.args...)
			if tt.stderr != "" {
				require.Equal(t, 1, code)
				require.Contains(t, stderr, tt.stderr)
				require.Equal(t, 1, bytes.Count([]byte(stderr), []byte("\n")))
			} else {
				require.Zero(t, code, stderr)
				require.Empty(t, stderr)
			}

			if tt.json {
				require.JSONEq(t, tt.stdout, stdout)
				require.Equal(t, 1, bytes.Count([]byte(stdout), []byte("\n")))
			} else {
				require.Equal(t, tt.stdout, stdout)
			}

			want := tt.initial
			if tt.updated != nil {
				want = *tt.updated
			}
			data, err := os.ReadFile(configPath)
			require.NoError(t, err)
			require.Equal(t, want, string(data))
		})
	}
}

func TestConfigCommandsCoreNotRunning(t *testing.T) {
	socketPath := cliSocketPath(t)
	for _, name := range []string{"spaces", "splits", "grants", "events"} {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, socketPath, name)
			require.Equal(t, 1, code)
			require.Empty(t, stdout)
			require.Equal(t, "inbie core is not running at "+socketPath+"; start it with \"inbie server run\"\n", stderr)
		})
	}
}

func runCLI(t *testing.T, socketPath string, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), cliTestTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := newRootCommand()
	cmd.SetArgs(append([]string{"--socket", socketPath}, args...))
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	err := cmd.ExecuteContext(ctx)
	code := 0
	if err != nil {
		code = 1
		printCommandError(cmd.ErrOrStderr(), err)
	}

	return stdout.String(), stderr.String(), code
}

func startCLICore(t *testing.T, data string) (string, string) {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	configPath := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(configPath, []byte(data), 0o600))

	configService := config.New(configPath, logger)
	ctx, cancel := context.WithTimeout(t.Context(), cliTestTimeout)
	defer cancel()
	require.NoError(t, configService.Load(ctx))

	socketPath := cliSocketPath(t)
	service := api.New(api.Config{SocketPath: socketPath}, logger, configService)

	done := make(chan error, 1)
	go func() {
		done <- service.Run(t.Context())
	}()
	t.Cleanup(func() {
		service.Stop()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(cliTestTimeout):
			require.Fail(t, "API service did not stop")
		}
	})

	require.Eventually(t, func() bool {
		_, err := os.Stat(socketPath)
		return err == nil
	}, cliTestTimeout, 10*time.Millisecond)

	return socketPath, configPath
}

func cliSocketPath(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })

	return filepath.Join(dir, "inbie.sock")
}
