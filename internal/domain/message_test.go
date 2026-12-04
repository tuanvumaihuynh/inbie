package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestFirstMessageID(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)

	id := domain.FirstMessageID(at)

	assert.Equal(t, domain.MessageID(at.UnixMilli()<<8), id)
	assert.Equal(t, int64(0), int64(id)&0xff)
	assert.True(t, at.Equal(id.Time()))
}

func TestNextMessageID(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	first := domain.FirstMessageID(at)

	tests := []struct {
		name string
		last domain.MessageID
		want domain.MessageID
	}{
		{name: "none taken", last: 0, want: first},
		{name: "older mail taken", last: first - 1, want: first},
		{name: "first taken", last: first, want: first | 1},
		{name: "sequence continues", last: first | 41, want: first | 42},
		{name: "full millisecond spills into the next", last: first | 0xff, want: first + 0x100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, domain.NextMessageID(at, tt.last))
		})
	}
}

func TestMessageAddressText(t *testing.T) {
	m := domain.Message{Addresses: []domain.Address{
		{Kind: domain.AddressKindTo, Email: "support@stint.dev"},
		{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
		{Kind: domain.AddressKindCc, Email: "ops@stint.dev", Name: "Ops"},
		{Kind: domain.AddressKindDeliveredTo, Email: "hello@stint.dev"},
		{Kind: domain.AddressKindBcc, Email: "me@stint.dev"},
	}}

	assert.Equal(t, "Lena Hoffmann lena@nordicstudio.co", m.FromText())
	assert.Equal(t, "support@stint.dev Ops ops@stint.dev me@stint.dev hello@stint.dev", m.ToText())
}
