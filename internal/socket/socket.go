package socket

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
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

var (
	// ErrPathTooLong is returned by Listen for a path longer than the OS accepts.
	ErrPathTooLong = errors.New("socket path is too long")

	// ErrInUse is returned by Listen when a server already answers on the socket.
	ErrInUse = errors.New("server endpoint is already in use")
)

// Listen listens on a new socket at path that only the current user can open. It fails
// with ErrInUse when a server answers on path, and otherwise removes the stale file there.
func Listen(path string) (net.Listener, error) {
	if len(path) > maxPathLength {
		return nil, fmt.Errorf("%w: %d bytes, at most %d", ErrPathTooLong, len(path), maxPathLength)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create socket dir: %w", err)
	}

	if conn, err := net.Dial("unix", path); err == nil {
		conn.Close()
		return nil, fmt.Errorf("%w at %s", ErrInUse, (&url.URL{Scheme: "unix", Path: path}).String())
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
