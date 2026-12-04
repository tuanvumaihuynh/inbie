package log

import (
	"log/slog"
	"os"
	"time"

	"github.com/lmittmann/tint"
)

// NewLogger creates a text logger on stderr and makes it the slog default. It writes
// to stderr so that the output of a CLI command stays clean.
func NewLogger(level slog.Level) *slog.Logger {
	handler := tint.NewTextHandler(os.Stderr, &tint.Options{
		Level:      level,
		TimeFormat: time.RFC3339,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Value.Kind() == slog.KindAny {
				if _, ok := a.Value.Any().(error); ok {
					return tint.Attr(9, a)
				}
			}

			return a
		},
	})

	logger := slog.New(handler)
	slog.SetDefault(logger)

	return logger
}
