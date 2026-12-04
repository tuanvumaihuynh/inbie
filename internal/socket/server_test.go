package socket_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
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
	done    chan error
}

// startServer serves handler on a socket in a short folder under /tmp.
func startServer(t *testing.T, handler http.Handler) testServer {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	path := filepath.Join(dir, "inbie.sock")
	listener, err := socket.Listen(path)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	srv := testServer{
		path:    path,
		client:  socket.NewHTTPClient(path),
		stopped: make(chan struct{}),
		cancel:  cancel,
		done:    make(chan error, 1),
	}

	go func() {
		srv.done <- socket.Serve(ctx, listener, handler, srv.stopped)
	}()

	return srv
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

func (s testServer) wait(t *testing.T) error {
	t.Helper()

	select {
	case err := <-s.done:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return")
		return nil
	}
}

func TestServeReleasesTheListenerWhenStopped(t *testing.T) {
	srv := startServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))

	body, err := srv.get(t)
	require.NoError(t, err)
	require.Equal(t, "ok", body)

	close(srv.stopped)
	require.NoError(t, srv.wait(t))

	_, err = net.Dial("unix", srv.path)
	require.Error(t, err)

	listener, err := socket.Listen(srv.path)
	require.NoError(t, err)
	require.NoError(t, listener.Close())
}

func TestServeStopsWhenTheContextEnds(t *testing.T) {
	srv := startServer(t, http.NotFoundHandler())

	srv.cancel()
	require.NoError(t, srv.wait(t))
}

func TestServeFinishesARequestInFlight(t *testing.T) {
	started := make(chan struct{})
	srv := startServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, "done")
	}))

	got := make(chan string, 1)
	go func() {
		body, _ := srv.get(t)
		got <- body
	}()

	<-started
	close(srv.stopped)

	require.Equal(t, "done", <-got)
	require.NoError(t, srv.wait(t))
}
