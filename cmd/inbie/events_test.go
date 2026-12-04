package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEventsCommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "text"},
		{name: "json", args: []string{"--json"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			socketPath, configPath := startCLICore(t, workSpace)
			ctx, cancel := context.WithTimeout(t.Context(), cliTestTimeout)
			defer cancel()

			lines := make(chan string, 2)
			var stderr bytes.Buffer
			cmd := newRootCommand()
			cmd.SetArgs(append([]string{"events", "--socket", socketPath}, tt.args...))
			cmd.SetOut(eventOutput{ctx: ctx, lines: lines})
			cmd.SetErr(&stderr)

			done := make(chan error, 1)
			go func() {
				done <- cmd.ExecuteContext(ctx)
			}()

			first := receiveEventLine(t, ctx, lines, done)
			stdout, editStderr, code := runCLI(t, socketPath, "splits", "set", "feeds", "--from", "*@example.com")
			require.Zero(t, code, editStderr)
			require.Empty(t, stdout)
			require.Empty(t, editStderr)
			second := receiveEventLine(t, ctx, lines, done)

			if tt.name == "json" {
				space := `"spaces":[{"id":"work","color":"blue","symbol":"briefcase","aliases":["a@x.com"]}]`
				require.JSONEq(t, fmt.Sprintf(`{"configLoaded":{"path":%q,"config":{%s}}}`, configPath, space), first)
				require.JSONEq(t, fmt.Sprintf(`{"configLoaded":{"path":%q,"config":{%s,"splits":[{"id":"feeds","from":["*@example.com"]}]}}}`, configPath, space), second)
			} else {
				require.Equal(t, fmt.Sprintf("config loaded %q (1 spaces, 0 splits, 0 grants)\n", configPath), first)
				require.Equal(t, fmt.Sprintf("config loaded %q (1 spaces, 1 splits, 0 grants)\n", configPath), second)
			}

			process, err := os.FindProcess(os.Getpid())
			require.NoError(t, err)
			require.NoError(t, process.Signal(os.Interrupt))

			select {
			case err := <-done:
				require.NoError(t, err)
				require.Empty(t, stderr.String())
			case <-ctx.Done():
				require.Fail(t, "events did not stop after Ctrl-C")
			}
		})
	}
}

type eventOutput struct {
	ctx   context.Context
	lines chan<- string
}

func (out eventOutput) Write(data []byte) (int, error) {
	select {
	case out.lines <- string(data):
		return len(data), nil
	case <-out.ctx.Done():
		return 0, fmt.Errorf("write event: %w", out.ctx.Err())
	}
}

func receiveEventLine(t *testing.T, ctx context.Context, lines <-chan string, done <-chan error) string {
	t.Helper()

	select {
	case line := <-lines:
		require.Equal(t, 1, bytes.Count([]byte(line), []byte("\n")))
		return line
	case err := <-done:
		require.FailNow(t, "events exited", "%v", err)
	case <-ctx.Done():
		require.FailNow(t, "timed out waiting for an event")
	}

	return ""
}
