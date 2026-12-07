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

func TestProviderOfIMAPHost(t *testing.T) {
	assert.Equal(t, domain.ProviderGmail, domain.ProviderOfIMAPHost("Imap.Gmail.com"))
	assert.Equal(t, domain.ProviderICloud, domain.ProviderOfIMAPHost("imap.mail.me.com"))
	assert.Equal(t, domain.ProviderOther, domain.ProviderOfIMAPHost("imap.stint.dev"))
	assert.Equal(t, domain.ProviderICloud, domain.Account{IMAPHost: "imap.mail.me.com"}.Provider())
}
