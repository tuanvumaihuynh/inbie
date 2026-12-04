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

func TestFirstMessageIDClamps(t *testing.T) {
	assert.Equal(t, domain.MessageID(0), domain.FirstMessageID(time.Date(1969, 7, 20, 20, 17, 0, 0, time.UTC)))
	assert.Equal(t, domain.FirstMessageID(domain.MaxMessageTime), domain.FirstMessageID(time.Date(292277026, 1, 1, 0, 0, 0, 0, time.UTC)))
	assert.Positive(t, domain.FirstMessageID(domain.MaxMessageTime))
}

func TestMessageIDRanges(t *testing.T) {
	second := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	ms := func(t time.Time) domain.MessageID { return domain.MessageID(t.UnixMilli() << 8) }

	tests := []struct {
		name string
		at   time.Time
		want [2]domain.MessageIDRange
	}{
		{
			name: "start of a second",
			at:   second,
			want: [2]domain.MessageIDRange{
				{First: ms(second), End: ms(second) + 0x100},
				{First: ms(second) + 0x100, End: ms(second.Add(time.Second))},
			},
		},
		{
			name: "inside a second",
			at:   second.Add(500 * time.Millisecond),
			want: [2]domain.MessageIDRange{
				{First: ms(second.Add(500 * time.Millisecond)), End: ms(second.Add(501 * time.Millisecond))},
				{First: ms(second.Add(501 * time.Millisecond)), End: ms(second.Add(time.Second))},
			},
		},
		{
			name: "last millisecond of a second",
			at:   second.Add(999 * time.Millisecond),
			want: [2]domain.MessageIDRange{
				{First: ms(second.Add(999 * time.Millisecond)), End: ms(second.Add(time.Second))},
				{First: ms(second.Add(time.Second)), End: ms(second.Add(time.Second))},
			},
		},
		{
			name: "before 1970",
			at:   time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC),
			want: [2]domain.MessageIDRange{
				{First: 0, End: 0x100},
				{First: 0x100, End: ms(time.Unix(1, 0))},
			},
		},
		{
			name: "after the last time",
			at:   domain.MaxMessageTime.Add(time.Hour),
			want: [2]domain.MessageIDRange{
				{First: ms(domain.MaxMessageTime), End: ms(domain.MaxMessageTime) + 0x100},
				{First: ms(domain.MaxMessageTime) + 0x100, End: ms(domain.MaxMessageTime.Add(time.Second))},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, domain.MessageIDRanges(tt.at))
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
