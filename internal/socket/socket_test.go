package socket_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/socket"
)

func TestListenReclaimsAStaleSocketAndServesOnlyTheOwner(t *testing.T) {
	path := socketPath(t)

	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	require.NoError(t, err)
	stale.SetUnlinkOnClose(false)
	require.NoError(t, stale.Close())
	_, err = os.Lstat(path)
	require.NoError(t, err, "the stale socket file is left behind")

	lock, err := socket.Acquire(path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, lock.Close()) })

	listener, err := lock.Listen()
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

func TestAcquireRefusesASecondHolder(t *testing.T) {
	path := socketPath(t)

	first, err := socket.Acquire(path)
	require.NoError(t, err)

	_, err = socket.Acquire(path)
	require.ErrorIs(t, err, socket.ErrCoreRunning)

	require.NoError(t, first.Close())

	second, err := socket.Acquire(path)
	require.NoError(t, err)
	require.NoError(t, second.Close())
}

func TestAcquireRefusesALongPath(t *testing.T) {
	path := "/tmp/" + strings.Repeat("x", 100) + ".sock"

	_, err := socket.Acquire(path)
	require.ErrorIs(t, err, socket.ErrPathTooLong)
}

// socketPath returns a socket path under /tmp, because the default temp folder on macOS
// makes socket paths longer than the OS accepts.
func socketPath(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	return filepath.Join(dir, "inbie.sock")
}
