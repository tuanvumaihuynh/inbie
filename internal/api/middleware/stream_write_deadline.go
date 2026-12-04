package middleware

import (
	"net/http"
	"slices"
	"time"
)

// StreamWriteDeadline lets a response to one of paths stay open while it has nothing to
// send: the connection has no write deadline between writes, and each write must finish
// within writeTimeout, so a client that stops reading cannot block the handler. The
// writes net/http makes after the handler returns, such as the last chunk, get the same
// bound. The server's read deadline still bounds reading the request; net/http lifts it
// once the request body has been read.
func StreamWriteDeadline(writeTimeout time.Duration, paths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !slices.Contains(paths, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			writer := &streamWriter{
				ResponseWriter: w,
				controller:     http.NewResponseController(w),
				writeTimeout:   writeTimeout,
			}
			next.ServeHTTP(writer, r)

			// A failure here leaves the server's own deadline, which also ends the write.
			_ = writer.begin()
		})
	}
}

type streamWriter struct {
	http.ResponseWriter

	controller   *http.ResponseController
	writeTimeout time.Duration
}

func (w *streamWriter) Write(p []byte) (int, error) {
	if err := w.begin(); err != nil {
		return 0, err
	}

	n, err := w.ResponseWriter.Write(p)
	if endErr := w.end(); err == nil {
		err = endErr
	}

	return n, err
}

// Flush has no error to return: a failed flush breaks the response, so the next Write
// fails. A deadline it leaves set does no harm, since each write sets its own.
func (w *streamWriter) Flush() {
	if w.begin() == nil && w.controller.Flush() == nil {
		_ = w.end()
	}
}

func (w *streamWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *streamWriter) begin() error {
	return w.controller.SetWriteDeadline(time.Now().Add(w.writeTimeout))
}

func (w *streamWriter) end() error {
	return w.controller.SetWriteDeadline(time.Time{})
}
