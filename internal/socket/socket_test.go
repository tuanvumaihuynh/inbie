package socket_test

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/socket"
)

func TestListenServesOnlyTheOwner(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	path := filepath.Join(dir, "inbie.sock")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	listener, err := socket.Listen(path)
	require.NoError(t, err)

	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "ok")
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })

	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, socket.BaseURL, nil)
	require.NoError(t, err)

	res, err := socket.NewHTTPClient(path).Do(req)
	require.NoError(t, err)
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, "ok", string(body))
}

func TestListenRefusesASocketInUse(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	path := filepath.Join(dir, "inbie.sock")
	first, err := socket.Listen(path)
	require.NoError(t, err)
	t.Cleanup(func() { first.Close() })

	_, err = socket.Listen(path)
	require.ErrorIs(t, err, socket.ErrInUse)
	require.ErrorContains(t, err, "unix://"+path)
	require.FileExists(t, path)
}

func TestListenRefusesALongPath(t *testing.T) {
	path := "/tmp/" + strings.Repeat("x", 100) + ".sock"

	_, err := socket.Listen(path)
	require.ErrorIs(t, err, socket.ErrPathTooLong)
}
