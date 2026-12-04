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
