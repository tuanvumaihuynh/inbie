package api_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/api"
	"github.com/tuanvumaihuynh/inbie/internal/build"
	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

const configFile = "# Work mail.\n" +
	"[spaces.work]\n" +
	"color = \"blue\" # team color\n" +
	"aliases = [\"a@x.com\"]\n"

type testCore struct {
	stop          func() error
	cancel        context.CancelFunc
	socketPath    string
	configPath    string
	configService *config.Service
	client        *connect.Client
}

// startCore serves the API on a socket, with a config service for a file holding data.
// The core stops when the test ends, and the test fails if it does not stop cleanly.
func startCore(t *testing.T, data string) testCore {
	t.Helper()

	return startCoreAt(t, data, filepath.Join(shortTempDir(t), "inbie.sock"))
}

// startCoreAt is startCore on a socket of the caller's choice.
func startCoreAt(t *testing.T, data, socketPath string) testCore {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	configPath := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(configPath, []byte(data), 0o600))

	configService := config.New(configPath, logger)
	require.NoError(t, configService.Load(context.Background()))

	service := api.New(
		api.Config{SocketPath: socketPath},
		logger,
		configService,
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- service.Run(ctx)
	}()

	stop := sync.OnceValue(func() error {
		service.Stop()
		return <-done
	})
	t.Cleanup(func() {
		cancel()
		require.NoError(t, stop())
	})

	transport := connecthttp.NewTransport(socket.NewHTTPClient(socketPath), socket.BaseURL)
	client := connect.NewClient(transport)

	core := inbiev1connect.NewCoreServiceClient(client)
	require.Eventually(t, func() bool {
		_, err := core.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
		return err == nil
	}, 2*time.Second, 10*time.Millisecond)

	return testCore{
		stop:          stop,
		cancel:        cancel,
		socketPath:    socketPath,
		configPath:    configPath,
		configService: configService,
		client:        client,
	}
}

func TestServiceAnswersGetVersionOverSocket(t *testing.T) {
	core := startCore(t, "")
	client := inbiev1connect.NewCoreServiceClient(core.client)

	res, err := client.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
	require.NoError(t, err)
	require.Equal(t, build.Get().Version, res.GetVersion())
	require.Equal(t, build.Get().GoVersion, res.GetGoVersion())
}

func TestRunRefusesASecondCoreOnTheSocket(t *testing.T) {
	core := startCore(t, "")
	second := api.New(
		api.Config{SocketPath: core.socketPath},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		core.configService,
	)

	// A second core that got the socket would serve until this ends.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := second.Run(ctx)
	require.ErrorIs(t, err, socket.ErrCoreRunning)

	client := inbiev1connect.NewCoreServiceClient(core.client)
	_, err = client.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
	require.NoError(t, err)
}

func TestRunStoppedEarlyLeavesTheSocketToTheNextCore(t *testing.T) {
	for range 20 {
		socketPath := filepath.Join(shortTempDir(t), "inbie.sock")
		first := api.New(
			api.Config{SocketPath: socketPath},
			slog.New(slog.NewTextHandler(io.Discard, nil)),
			config.New(filepath.Join(t.TempDir(), "config.toml"), slog.New(slog.NewTextHandler(io.Discard, nil))),
		)
		first.Stop()
		require.NoError(t, first.Run(context.Background()))
		require.NoFileExists(t, socketPath)

		next := startCoreAt(t, "", socketPath)

		_, err := inbiev1connect.NewCoreServiceClient(next.client).GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
		require.NoError(t, err)
		require.FileExists(t, socketPath)
	}
}

func TestGetConfig(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	res, err := client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)
	require.Equal(t, core.configPath, res.GetPath())
	require.Empty(t, res.GetProblems())
	require.Len(t, res.GetConfig().GetSpaces(), 1)
	require.Equal(t, "work", res.GetConfig().GetSpaces()[0].GetId())
	require.Equal(t, "blue", res.GetConfig().GetSpaces()[0].GetColor())
	require.Equal(t, []string{"a@x.com"}, res.GetConfig().GetSpaces()[0].GetAliases())

	require.NoError(t, os.WriteFile(core.configPath, []byte("[spaces.work]\ncolor = \n"), 0o600))
	require.NoError(t, core.configService.Load(context.Background()))

	res, err = client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)
	require.Len(t, res.GetConfig().GetSpaces(), 1)
	require.Len(t, res.GetProblems(), 1)
	require.Equal(t, inbiev1.Problem_SEVERITY_ERROR, res.GetProblems()[0].GetSeverity())
	require.Equal(t, int32(2), res.GetProblems()[0].GetLine())
	require.NotEmpty(t, res.GetProblems()[0].GetMessage())
}

func TestPutSpaceKeepsComments(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "work", Color: "green", Aliases: []string{"a@x.com"}},
	})
	require.NoError(t, err)

	_, err = client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "home", Color: "teal", Symbol: "house", Aliases: []string{"b@x.com"}},
	})
	require.NoError(t, err)

	data, err := os.ReadFile(core.configPath)
	require.NoError(t, err)
	require.Equal(t, "# Work mail.\n"+
		"[spaces.work]\n"+
		"color = \"green\" # team color\n"+
		"aliases = [\"a@x.com\"]\n"+
		"\n"+
		"[spaces.home]\n"+
		"color = \"teal\"\n"+
		"symbol = \"house\"\n"+
		"aliases = [\"b@x.com\"]\n", string(data))
}

func TestPutSpaceRejectsAnInvalidSpace(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "work", Color: "mauve", Aliases: []string{"a@x.com"}},
	})
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.ErrorContains(t, err, "color must be one of")

	data, err := os.ReadFile(core.configPath)
	require.NoError(t, err)
	require.Equal(t, configFile, string(data))
}

func TestDeleteSpaceNotFound(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.DeleteSpace(context.Background(), &inbiev1.DeleteSpaceRequest{Id: "home"})
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	require.ErrorContains(t, err, `space "home" not found`)
}

func TestStreamEventsSendsTheConfigThenEachLoad(t *testing.T) {
	core := startCore(t, configFile)
	events := inbiev1connect.NewEventServiceClient(core.client)
	configs := inbiev1connect.NewConfigServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	res, err := stream.Receive()
	require.NoError(t, err)
	require.Equal(t, core.configPath, res.GetConfigLoaded().GetPath())
	require.Len(t, res.GetConfigLoaded().GetConfig().GetSpaces(), 1)

	_, err = configs.PutSplit(context.Background(), &inbiev1.PutSplitRequest{
		Split: &inbiev1.Split{Id: "feeds", From: []string{"*@substack.com"}},
	})
	require.NoError(t, err)

	res, err = stream.Receive()
	require.NoError(t, err)
	require.Len(t, res.GetConfigLoaded().GetConfig().GetSplits(), 1)
	require.Equal(t, "feeds", res.GetConfigLoaded().GetConfig().GetSplits()[0].GetId())
	require.Empty(t, res.GetConfigLoaded().GetProblems())
}

func TestStopEndsOpenStreams(t *testing.T) {
	core := startCore(t, configFile)
	events := inbiev1connect.NewEventServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	_, err = stream.Receive()
	require.NoError(t, err)

	start := time.Now()
	require.NoError(t, core.stop())
	require.Less(t, time.Since(start), time.Second)

	_, err = stream.Receive()
	require.ErrorIs(t, err, io.EOF)
}

func TestCancelEndsOpenStreams(t *testing.T) {
	core := startCore(t, configFile)
	events := inbiev1connect.NewEventServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	_, err = stream.Receive()
	require.NoError(t, err)

	core.cancel()

	_, err = stream.Receive()
	require.ErrorIs(t, err, io.EOF)
}

// shortTempDir returns a folder under /tmp, because the default temp folder on macOS
// makes socket paths longer than the OS accepts.
func shortTempDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	return dir
}
