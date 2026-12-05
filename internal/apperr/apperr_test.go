package apperr

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestError(t *testing.T) {
	tests := []struct {
		err  *Error
		kind Kind
	}{
		{err: Internal("a"), kind: KindInternal},
		{err: Invalid("a"), kind: KindInvalid},
		{err: NotFound("a"), kind: KindNotFound},
		{err: Conflict("a"), kind: KindConflict},
		{err: FailedPrecondition("a"), kind: KindFailedPrecondition},
		{err: Unavailable("a"), kind: KindUnavailable},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.kind, tt.err.Kind)
		assert.EqualError(t, tt.err, "a")
	}

	var nilErr *Error
	assert.Empty(t, nilErr.Error())
	assert.Equal(t, KindInternal, (&Error{}).Kind)

	wrapped := fmt.Errorf("add account: %w", NotFound("account not found"))
	appErr, ok := errors.AsType[*Error](wrapped)
	assert.True(t, ok)
	assert.Equal(t, KindNotFound, appErr.Kind)
}
