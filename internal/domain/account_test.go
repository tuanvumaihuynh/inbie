package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestAccountIsGmail(t *testing.T) {
	assert.True(t, domain.Account{IMAPHost: "imap.gmail.com"}.IsGmail())
	assert.True(t, domain.Account{IMAPHost: "IMAP.Gmail.com"}.IsGmail())
	assert.False(t, domain.Account{IMAPHost: "imap.stint.dev"}.IsGmail())
	assert.False(t, domain.Account{IMAPHost: "gmail.com"}.IsGmail())
}
