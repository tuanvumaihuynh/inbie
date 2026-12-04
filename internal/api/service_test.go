package api_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/api"
	"github.com/tuanvumaihuynh/inbie/internal/build"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

func TestServiceAnswersGetVersionOverSocket(t *testing.T) {
	path := filepath.Join(shortTempDir(t), "inbie.sock")
	service := api.New(api.Config{SocketPath: path}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	done := make(chan error, 1)
	go func() {
		done <- service.Run(context.Background())
	}()

	transport := connecthttp.NewTransport(socket.NewHTTPClient(path), socket.BaseURL)
	client := inbiev1connect.NewCoreServiceClient(connect.NewClient(transport))

	var res *inbiev1.GetVersionResponse
	require.Eventually(t, func() bool {
		var err error
		res, err = client.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
		return err == nil
	}, 2*time.Second, 10*time.Millisecond)

	require.Equal(t, build.Get().Version, res.GetVersion())
	require.Equal(t, build.Get().GoVersion, res.GetGoVersion())

	service.Stop()
	require.NoError(t, <-done)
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
