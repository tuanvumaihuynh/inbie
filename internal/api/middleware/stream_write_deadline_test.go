package middleware_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/api/middleware"
)

type timeouts struct {
	server time.Duration
	write  time.Duration
}

// serve runs handler behind StreamWriteDeadline for /stream, on a server whose read and
// write timeouts are both timeouts.server, and returns its address and server.
func serve(t *testing.T, timeouts timeouts, handler http.HandlerFunc) (string, *http.Server) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := &http.Server{
		Handler:           middleware.StreamWriteDeadline(timeouts.write, "/stream")(handler),
		ReadTimeout:       timeouts.server,
		WriteTimeout:      timeouts.server,
		ReadHeaderTimeout: timeouts.server,
	}

	go func() {
		_ = srv.Serve(listener)
	}()
	t.Cleanup(func() { srv.Close() })

	return listener.Addr().String(), srv
}

func TestStreamWriteDeadlineKeepsTheRequestReadDeadline(t *testing.T) {
	read := make(chan error, 1)
	addr, _ := serve(t, timeouts{server: 200 * time.Millisecond, write: time.Second}, func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		read <- err
	})

	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer conn.Close()

	_, err = io.WriteString(conn, "POST /stream HTTP/1.1\r\nHost: test\r\nContent-Length: 10\r\n\r\nab")
	require.NoError(t, err)

	select {
	case err := <-read:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("reading an incomplete request did not time out")
	}
}

func TestStreamWriteDeadlineKeepsAnIdleStreamOpen(t *testing.T) {
	canceled := make(chan error, 1)
	addr, _ := serve(t, timeouts{server: 200 * time.Millisecond, write: time.Second}, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)

		_, _ = io.WriteString(w, "first\n")
		w.(http.Flusher).Flush()

		time.Sleep(600 * time.Millisecond)
		canceled <- r.Context().Err()

		_, _ = io.WriteString(w, "second\n")
		w.(http.Flusher).Flush()
	})

	res, err := http.Post("http://"+addr+"/stream", "text/plain", strings.NewReader("hello"))
	require.NoError(t, err)
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, "first\nsecond\n", string(body))
	require.NoError(t, <-canceled)
}

func TestStreamWriteDeadlineBoundsAWriteToAClientThatStopsReading(t *testing.T) {
	writing := make(chan struct{})
	failed := make(chan error, 1)
	addr, srv := serve(t, timeouts{server: time.Minute, write: 100 * time.Millisecond}, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		close(writing)

		chunk := make([]byte, 64<<10)
		for {
			if _, err := w.Write(chunk); err != nil {
				failed <- err
				return
			}
			w.(http.Flusher).Flush()
		}
	})

	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer conn.Close()

	_, err = io.WriteString(conn, "POST /stream HTTP/1.1\r\nHost: test\r\nContent-Length: 0\r\n\r\n")
	require.NoError(t, err)
	<-writing

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	require.NoError(t, srv.Shutdown(ctx))
	require.Less(t, time.Since(start), 2*time.Second)
	require.Error(t, <-failed)
}

func TestStreamWriteDeadlineLeavesOtherPathsAlone(t *testing.T) {
	addr, _ := serve(t, timeouts{server: 200 * time.Millisecond, write: time.Second}, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		time.Sleep(400 * time.Millisecond)
		_, _ = io.WriteString(w, "late")
	})

	res, err := http.Post("http://"+addr+"/other", "text/plain", strings.NewReader("hello"))
	if err == nil {
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
	}
	require.Error(t, err)
}
