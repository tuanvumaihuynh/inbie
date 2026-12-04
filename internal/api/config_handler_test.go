package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

type failingConfigService struct {
	ConfigService
	err error
}

func (f failingConfigService) PutSpace(context.Context, config.Space) error {
	return f.err
}

func (f failingConfigService) DeleteSpace(context.Context, string) error {
	return f.err
}

func TestConfigHandlerMapsWriteErrors(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		code    connect.Code
		message string
		logged  bool
	}{
		{
			name:    "invalid",
			err:     fmt.Errorf("%w: 1:9: error: bad", config.ErrInvalid),
			code:    connect.CodeInvalidArgument,
			message: "config has errors: 1:9: error: bad",
		},
		{
			name:    "not found",
			err:     fmt.Errorf("apply edits: spaces.work: %w", config.ErrTableNotFound),
			code:    connect.CodeNotFound,
			message: `space "work" not found`,
		},
		{
			name:    "not editable",
			err:     fmt.Errorf("space %q is %w at line 3; edit it in the file", "work", config.ErrNotEditable),
			code:    connect.CodeFailedPrecondition,
			message: `space "work" is written as dotted keys or an inline table at line 3; edit it in the file`,
		},
		{
			name:    "file kept changing",
			err:     config.ErrFileChanged,
			code:    connect.CodeAborted,
			message: config.ErrFileChanged.Error(),
		},
		{
			name:    "canceled",
			err:     fmt.Errorf("write config: %w", context.Canceled),
			code:    connect.CodeCanceled,
			message: "write config: context canceled",
		},
		{
			name:    "deadline exceeded",
			err:     fmt.Errorf("write config: %w", context.DeadlineExceeded),
			code:    connect.CodeDeadlineExceeded,
			message: "write config: context deadline exceeded",
		},
		{
			name:    "unexpected",
			err:     errors.New("replace config: permission denied on /secret/path"),
			code:    connect.CodeInternal,
			message: "write config failed",
			logged:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			handler := configHandler{
				logger:        slog.New(slog.NewTextHandler(&logs, nil)),
				configService: failingConfigService{err: tt.err},
			}

			_, putErr := handler.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{Space: &inbiev1.Space{Id: "work"}})
			_, deleteErr := handler.DeleteSpace(context.Background(), &inbiev1.DeleteSpaceRequest{Id: "work"})

			for _, err := range []error{putErr, deleteErr} {
				var connectErr *connect.Error
				require.ErrorAs(t, err, &connectErr)
				require.Equal(t, tt.code, connectErr.Code())
				require.Equal(t, tt.message, connectErr.Message())
			}

			if tt.logged {
				require.Equal(t, 2, bytes.Count(logs.Bytes(), []byte("write config failed")))
				require.Contains(t, logs.String(), "permission denied")
			} else {
				require.Empty(t, logs.String())
			}
		})
	}
}
