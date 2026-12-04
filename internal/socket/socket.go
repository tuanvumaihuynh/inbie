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
	"syscall"
	"time"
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
	// ErrPathTooLong is returned by Acquire for a path longer than the OS accepts.
	ErrPathTooLong = errors.New("socket path is too long")

	// ErrCoreRunning is returned by Acquire when another core holds the socket, and by
	// Listen when something answers on it.
	ErrCoreRunning = errors.New("another core is running on this socket")

	// ErrNotSocket is returned by Listen when the path holds anything but a socket.
	ErrNotSocket = errors.New("the socket path holds a file that is not a socket")
)

// answerTimeout bounds the check for something behind an existing socket file. A socket
// nobody listens on refuses at once.
const answerTimeout = 200 * time.Millisecond

// Lock is the right to serve the socket at one path. A core holds it for as long as it
// serves, so that a second core never takes the socket from it.
type Lock struct {
	path string
	file *os.File
	// socket is the file Listen made, nil before that.
	socket os.FileInfo
}

// Acquire locks the socket at path through the file path.lock. That file is never
// removed: two cores could otherwise each lock a file of their own.
func Acquire(path string) (*Lock, error) {
	if len(path) > maxPathLength {
		return nil, fmt.Errorf("%w: %d bytes, at most %d", ErrPathTooLong, len(path), maxPathLength)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create socket dir: %w", err)
	}

	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open socket lock: %w", err)
	}

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()

		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w: %s", ErrCoreRunning, path)
		}

		return nil, fmt.Errorf("lock socket: %w", err)
	}

	return &Lock{path: path, file: file}, nil
}

// Listen listens on a new socket file that only the current user can open. It replaces a
// socket file nothing listens on, and leaves everything else at the path alone.
func (l *Lock) Listen() (net.Listener, error) {
	if err := removeStale(l.path); err != nil {
		return nil, err
	}

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: l.path, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("listen on socket: %w", err)
	}

	// A listener removes its file by path, so a late close could remove the socket of a
	// later core. Lock.Close removes it instead.
	listener.SetUnlinkOnClose(false)

	l.socket, err = os.Lstat(l.path)
	if err != nil {
		listener.Close()
		return nil, fmt.Errorf("stat socket: %w", err)
	}

	if err := os.Chmod(l.path, 0o600); err != nil {
		listener.Close()
		return nil, fmt.Errorf("chmod socket: %w", err)
	}

	return listener, nil
}

// Close removes the socket file Listen made, unless another has taken its place, and gives
// up the lock. Close the listener first.
func (l *Lock) Close() error {
	removeErr := l.removeSocket()

	if err := l.file.Close(); err != nil {
		return errors.Join(removeErr, fmt.Errorf("close socket lock: %w", err))
	}

	return removeErr
}

func (l *Lock) removeSocket() error {
	if l.socket == nil {
		return nil
	}

	info, err := os.Lstat(l.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("stat socket: %w", err)
	}

	if !os.SameFile(info, l.socket) {
		return nil
	}

	if err := os.Remove(l.path); err != nil {
		return fmt.Errorf("remove socket: %w", err)
	}

	return nil
}

// removeStale removes the socket file at path when nothing listens on it.
func removeStale(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("stat socket path: %w", err)
	}

	if info.Mode()&fs.ModeSocket == 0 {
		return fmt.Errorf("%w: %s", ErrNotSocket, path)
	}

	conn, err := net.DialTimeout("unix", path, answerTimeout)
	if err == nil {
		conn.Close()
		return fmt.Errorf("%w: %s", ErrCoreRunning, path)
	}

	// Only a refusal shows that nothing listens. After any other failure the file stays.
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check the existing socket: %w", err)
	}

	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove stale socket: %w", err)
	}

	return nil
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
