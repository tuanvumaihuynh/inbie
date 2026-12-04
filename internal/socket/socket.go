package socket

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
)

// DefaultPath returns the socket path the core listens on when none is given.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("user config dir: %w", err)
	}

	return filepath.Join(dir, "Inbie", "inbie.sock"), nil
}

// maxPathLength is the longest socket path macOS accepts: sun_path holds 104 bytes,
// one of them the terminating NUL.
const maxPathLength = 103

// ErrPathTooLong is returned by Listen for a path longer than the OS accepts.
var ErrPathTooLong = errors.New("socket path is too long")

// Listen removes a stale socket file at path and listens on a new one that only the
// current user can open.
func Listen(path string) (net.Listener, error) {
	if len(path) > maxPathLength {
		return nil, fmt.Errorf("%w: %d bytes, at most %d", ErrPathTooLong, len(path), maxPathLength)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create socket dir: %w", err)
	}

	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("remove stale socket: %w", err)
	}

	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen on socket: %w", err)
	}

	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return nil, fmt.Errorf("chmod socket: %w", err)
	}

	return listener, nil
}

// BaseURL is the URL a Connect client uses with NewHTTPClient. The host is ignored.
const BaseURL = "http://inbie"

// NewHTTPClient returns an HTTP client that sends every request to the socket at path.
func NewHTTPClient(path string) *http.Client {
	var dialer net.Dialer

	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", path)
			},
		},
	}
}
