package socket_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/socket"
)

type testServer struct {
	path    string
	client  *http.Client
	stopped chan struct{}
	cancel  context.CancelFunc

	// wait returns what Serve returned, or an error when it does not return in time.
	wait func() error
}

// startServer serves handler on a socket in a short folder under /tmp.
func startServer(t *testing.T, handler http.Handler) testServer {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	return startServerAt(t, filepath.Join(dir, "inbie.sock"), handler)
}

// startServerAt serves handler on a socket at path until the test ends.
func startServerAt(t *testing.T, path string, handler http.Handler) testServer {
	t.Helper()

	lock, listener := listen(t, path)

	ctx, cancel := context.WithCancel(context.Background())

	srv := testServer{
		path:    path,
		client:  socket.NewHTTPClient(path),
		stopped: make(chan struct{}),
		cancel:  cancel,
	}

	done := make(chan error, 1)
	go func() {
		err := socket.Serve(ctx, listener, handler, srv.stopped)
		done <- errors.Join(err, lock.Close())
	}()

	srv.wait = sync.OnceValue(func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(2 * time.Second):
			return errors.New("Serve did not return")
		}
	})

	t.Cleanup(func() {
		cancel()
		require.NoError(t, srv.wait())
	})

	return srv
}

// listen locks the socket at path and listens on it.
func listen(t *testing.T, path string) (*socket.Lock, net.Listener) {
	t.Helper()

	lock, err := socket.Acquire(path)
	require.NoError(t, err)

	listener, err := lock.Listen()
	require.NoError(t, err)

	return lock, listener
}

func (s testServer) get(t *testing.T) (string, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, socket.BaseURL, nil)
	require.NoError(t, err)

	res, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)

	return string(body), err
}

func TestServeReleasesTheListenerWhenStopped(t *testing.T) {
	srv := startServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))

	body, err := srv.get(t)
	require.NoError(t, err)
	require.Equal(t, "ok", body)

	close(srv.stopped)
	require.NoError(t, srv.wait())

	_, err = net.Dial("unix", srv.path)
	require.Error(t, err)

	lock, listener := listen(t, srv.path)
	require.NoError(t, listener.Close())
	require.NoError(t, lock.Close())
}

// slowListener takes a moment to close, so that a close left running is seen.
type slowListener struct {
	net.Listener
	closed atomic.Bool
}

func (l *slowListener) Close() error {
	time.Sleep(10 * time.Millisecond)
	err := l.Listener.Close()
	l.closed.Store(true)

	return err
}

func TestServeClosesTheListenerBeforeItReturns(t *testing.T) {
	stopped := make(chan struct{})
	close(stopped)

	for range 20 {
		lock, listener := listen(t, socketPath(t))
		slow := &slowListener{Listener: listener}

		require.NoError(t, socket.Serve(context.Background(), slow, http.NotFoundHandler(), stopped))
		require.True(t, slow.closed.Load())
		require.NoError(t, lock.Close())
	}
}

func TestServeStopsWhenTheContextEnds(t *testing.T) {
	srv := startServer(t, http.NotFoundHandler())

	srv.cancel()
	require.NoError(t, srv.wait())
}

func TestServeFinishesARequestInFlight(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	srv := startServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, "done")
	}))

	// Registered after startServer, so it runs first and frees a handler left waiting
	// when an assertion below fails.
	releaseOnce := sync.OnceFunc(func() { close(release) })
	t.Cleanup(releaseOnce)

	got := make(chan string, 1)
	go func() {
		body, _ := srv.get(t)
		got <- body
	}()

	waitFor(t, started)
	close(srv.stopped)

	require.Eventually(t, func() bool {
		conn, err := net.Dial("unix", srv.path)
		if err == nil {
			conn.Close()
		}
		return err != nil
	}, 2*time.Second, 10*time.Millisecond, "the listener stayed open")

	releaseOnce()

	select {
	case body := <-got:
		require.Equal(t, "done", body)
	case <-time.After(2 * time.Second):
		t.Fatal("the request in flight did not finish")
	}

	require.NoError(t, srv.wait())
}

func TestServeWithAnEndedContextFreesThePathForAnotherServer(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	path := filepath.Join(dir, "inbie.sock")
	ended, cancel := context.WithCancel(context.Background())
	cancel()

	for range 50 {
		lock, inner := listen(t, path)

		listener := &closeRecorder{Listener: inner}
		require.NoError(t, socket.Serve(ended, listener, http.NotFoundHandler(), nil))
		require.True(t, listener.closed.Load(), "Serve returned with the listener open")
		require.NoError(t, lock.Close())
	}

	srv := startServerAt(t, path, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))

	for range 5 {
		body, err := srv.get(t)
		require.NoError(t, err)
		require.Equal(t, "ok", body)
		time.Sleep(20 * time.Millisecond)
	}
}

// closeRecorder records whether the listener has been closed.
type closeRecorder struct {
	net.Listener
	closed atomic.Bool
}

func (l *closeRecorder) Close() error {
	l.closed.Store(true)
	return l.Listener.Close()
}

// failingListener accepts one connection, then fails for good once release closes.
type failingListener struct {
	net.Listener
	accepted int
	release  chan struct{}
}

var errAccept = errors.New("accept failed for good")

func (l *failingListener) Accept() (net.Conn, error) {
	l.accepted++
	if l.accepted == 1 {
		return l.Listener.Accept()
	}

	<-l.release

	return nil, errAccept
}

func TestServeClosesOpenConnectionsWhenAcceptFails(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	path := filepath.Join(dir, "inbie.sock")
	lock, inner := listen(t, path)
	t.Cleanup(func() { lock.Close() })

	listener := &failingListener{Listener: inner, release: make(chan struct{})}
	handlerDone := make(chan error, 1)
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(listener.release)
		<-r.Context().Done()
		handlerDone <- r.Context().Err()
	})

	done := make(chan error, 1)
	go func() {
		done <- socket.Serve(context.Background(), listener, handler, nil)
	}()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, socket.BaseURL, nil)
	require.NoError(t, err)

	requestErr := make(chan error, 1)
	go func() {
		res, err := socket.NewHTTPClient(path).Do(req)
		if err == nil {
			res.Body.Close()
		}
		requestErr <- err
	}()

	select {
	case err := <-done:
		require.ErrorIs(t, err, errAccept)
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return")
	}

	select {
	case err := <-handlerDone:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("the open connection stayed open")
	}

	select {
	case err := <-requestErr:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("the request did not end")
	}
}

func waitFor(t *testing.T, ch <-chan struct{}) {
	t.Helper()

	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out")
	}
}
