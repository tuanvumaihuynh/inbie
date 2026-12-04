package api

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
)

// serviceError turns an error from a service into what the client sees. An apperr.Error
// keeps its message; an internal one is logged with its cause first. Any other error is
// logged, and the client gets only "<operation> failed".
func serviceError(ctx context.Context, logger *slog.Logger, operation string, err error) error {
	if appErr, ok := errors.AsType[*apperr.Error](err); ok {
		code := connectCodeOf(appErr.Kind)
		if code == connect.CodeInternal {
			logger.ErrorContext(ctx, "request failed",
				slog.String("operation", operation),
				slog.Any("error", err),
			)
		}

		return connect.NewError(code, appErr.Message)
	}

	switch {
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, err.Error())
	}

	logger.ErrorContext(ctx, "request failed",
		slog.String("operation", operation),
		slog.Any("error", err),
	)

	return connect.NewError(connect.CodeInternal, operation+" failed")
}

// connectCodeOf maps a Kind to a Connect code.
func connectCodeOf(kind apperr.Kind) connect.Code {
	switch kind {
	case apperr.KindInvalid:
		return connect.CodeInvalidArgument
	case apperr.KindNotFound:
		return connect.CodeNotFound
	case apperr.KindConflict:
		return connect.CodeAlreadyExists
	case apperr.KindFailedPrecondition:
		return connect.CodeFailedPrecondition
	case apperr.KindUnavailable:
		return connect.CodeUnavailable
	default:
		return connect.CodeInternal
	}
}
