package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestBaseSubject(t *testing.T) {
	tests := map[string]string{
		"Invoice":                  "Invoice",
		"Re: Invoice":              "Invoice",
		"RE:Invoice":               "Invoice",
		"Fwd: re: FW: Invoice  ":   "Invoice",
		"AW: Rechnung":             "Rechnung",
		"Re: Hóa đơn tháng 12":     "Hóa đơn tháng 12",
		"Regarding the invoice":    "Regarding the invoice",
		"Re:":                      "",
		"":                         "",
		"  Tr: Sv: Re: Fwd: hello": "hello",
	}
	for subject, want := range tests {
		assert.Equal(t, want, domain.BaseSubject(subject), subject)
	}
}

func TestTrashScopeIncludes(t *testing.T) {
	tests := []struct {
		scope                      domain.TrashScope
		plain, trashed, junk, both bool
	}{
		{scope: domain.TrashScopeOutside, plain: true},
		{scope: domain.TrashScopeOnly, trashed: true, both: true},
		{scope: domain.TrashScopeJunk, junk: true, both: true},
		{scope: domain.TrashScopeAll, plain: true, trashed: true, junk: true, both: true},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.plain, tt.scope.Includes(false, false), tt.scope)
		assert.Equal(t, tt.trashed, tt.scope.Includes(true, false), tt.scope)
		assert.Equal(t, tt.junk, tt.scope.Includes(false, true), tt.scope)
		assert.Equal(t, tt.both, tt.scope.Includes(true, true), tt.scope)
	}
}
