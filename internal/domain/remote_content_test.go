package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestNormalizeTrustedSender(t *testing.T) {
	tests := []struct {
		sender string
		want   string
		ok     bool
	}{
		{sender: " Lena@NordicStudio.co ", want: "lena@nordicstudio.co", ok: true},
		{sender: "Example.com", want: "example.com", ok: true},
		{sender: "@news.example.com", want: "example.com", ok: true},
		{sender: "inspire.pinterest.com", want: "pinterest.com", ok: true},
		{sender: "mail.example.co.uk", want: "example.co.uk", ok: true},
		{sender: "news@mail.example.co.uk", want: "news@mail.example.co.uk", ok: true},
		{sender: "shop.github.io", want: "shop.github.io", ok: true},
		{sender: "192.168.1.10", want: "192.168.1.10", ok: true},
		{sender: "co.uk"},
		{sender: "@github.io"},
		{sender: ""},
		{sender: "example"},
		{sender: "lena@localhost"},
		{sender: "@"},
		{sender: "lena@"},
		{sender: "a@b@example.com"},
		{sender: "lena hoffmann@example.com"},
		{sender: ".example.com"},
		{sender: "example.com."},
		{sender: "example..com"},
	}
	for _, tt := range tests {
		t.Run(tt.sender, func(t *testing.T) {
			got, ok := domain.NormalizeTrustedSender(tt.sender)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSenderTrustDomain(t *testing.T) {
	tests := []struct {
		email string
		want  string
	}{
		{email: "news@inspire.pinterest.com", want: "pinterest.com"},
		{email: "recommendations@discover.pinterest.com", want: "pinterest.com"},
		{email: "shop@mail.example.co.uk", want: "example.co.uk"},
		{email: "lena@nordicstudio.co", want: "nordicstudio.co"},
		{email: "Lena@Example.COM", want: "example.com"},
		{email: "admin@192.168.1.10", want: "192.168.1.10"},
		{email: "root@localhost"},
		{email: "spam@co.uk"},
		{email: "noaddress"},
		{email: ""},
	}
	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			assert.Equal(t, tt.want, domain.SenderTrustDomain(tt.email))
		})
	}
}

func TestTrustsSender(t *testing.T) {
	trusted := map[string]bool{"lena@nordicstudio.co": true, "example.com": true, "co.uk": true}

	tests := []struct {
		email string
		want  bool
	}{
		{email: "lena@nordicstudio.co", want: true},
		{email: "mai@nordicstudio.co"},
		{email: "news@example.com", want: true},
		{email: "news@mail.example.com", want: true},
		{email: "news@notexample.com"},
		{email: "shop@store.co.uk", want: true},
		{email: "noaddress"},
	}
	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			assert.Equal(t, tt.want, domain.TrustsSender(trusted, tt.email))
		})
	}
}
