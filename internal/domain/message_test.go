package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestMessageIDsAt(t *testing.T) {
	second := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	first := domain.MessageID(second.Unix() * domain.MessageIDsPerSecond)

	tests := []struct {
		name string
		at   time.Time
		want domain.MessageIDRange
	}{
		{
			name: "start of a second",
			at:   second,
			want: domain.MessageIDRange{First: first, Last: first + 0xfffff},
		},
		{
			name: "any millisecond takes its whole second",
			at:   second.Add(999 * time.Millisecond),
			want: domain.MessageIDRange{First: first, Last: first + 0xfffff},
		},
		{
			name: "the epoch",
			at:   time.Unix(0, 0),
			want: domain.MessageIDRange{First: 0, Last: 0xfffff},
		},
		{
			name: "before 1970 floors to the earlier second",
			at:   time.Unix(-1, 500_000_000),
			want: domain.MessageIDRange{First: -1 << 20, Last: -1},
		},
		{
			name: "1960",
			at:   time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC),
			want: domain.MessageIDRange{
				First: domain.MessageID(time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC).Unix() << 20),
				Last:  domain.MessageID(time.Date(1960, 1, 1, 0, 0, 1, 0, time.UTC).Unix()<<20) - 1,
			},
		},
		{
			name: "the first time",
			at:   domain.MinMessageTime,
			want: domain.MessageIDRange{First: math.MinInt64, Last: math.MinInt64 + 0xfffff},
		},
		{
			name: "the last time",
			at:   domain.MaxMessageTime,
			want: domain.MessageIDRange{First: math.MaxInt64 - 0xfffff, Last: math.MaxInt64},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := domain.MessageIDsAt(tt.at)
			assert.True(t, ok)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.at.Truncate(time.Second).UTC(), got.First.Time())
			assert.Equal(t, got.First.Time(), got.Last.Time())
		})
	}
}

func TestMessageIDsAtOutOfRange(t *testing.T) {
	for _, at := range []time.Time{
		domain.MinMessageTime.Add(-time.Nanosecond),
		domain.MaxMessageTime.Add(time.Nanosecond),
		time.Date(300000, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(-300000, 1, 1, 0, 0, 0, 0, time.UTC),
	} {
		_, ok := domain.MessageIDsAt(at)
		assert.False(t, ok, at)
	}
}

func TestMessageIDsSortByReceiveSecond(t *testing.T) {
	var last domain.MessageIDRange
	for i, at := range []time.Time{
		domain.MinMessageTime,
		time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Unix(-1, 0),
		time.Unix(0, 0),
		time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
		domain.MaxMessageTime,
	} {
		ids, ok := domain.MessageIDsAt(at)
		assert.True(t, ok)

		if i > 0 {
			assert.Greater(t, ids.First, last.Last, at)
		}

		last = ids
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

func TestSearchFilterTrashScope(t *testing.T) {
	trash, sent := domain.MailboxRoleTrash, domain.MailboxRoleSent

	assert.Equal(t, domain.TrashScopeOutside, domain.SearchFilter{}.TrashScope())
	assert.Equal(t, domain.TrashScopeOutside, domain.SearchFilter{Role: &sent}.TrashScope())
	assert.Equal(t, domain.TrashScopeOnly, domain.SearchFilter{Role: &trash}.TrashScope())
	assert.Equal(t, domain.TrashScopeAll, domain.SearchFilter{Anywhere: true}.TrashScope())
	assert.Equal(t, domain.TrashScopeAll, domain.SearchFilter{Role: &trash, Anywhere: true}.TrashScope())
}

func TestDeliveredToFilterUnion(t *testing.T) {
	a := domain.DeliveredToFilter{Domains: []string{"x.com"}, Except: []string{"b@x.com", "c@x.com"}}
	b := domain.DeliveredToFilter{Addresses: []string{"b@x.com"}, Domains: []string{"y.com"}, Except: []string{"d@y.com"}}

	got := a.Union(b)
	assert.Equal(t, domain.DeliveredToFilter{
		Addresses: []string{"b@x.com"},
		Domains:   []string{"x.com", "y.com"},
		Except:    []string{"c@x.com", "d@y.com"},
	}, got)

	for _, address := range []string{"a@x.com", "b@x.com", "c@x.com", "d@y.com", "e@y.com", "f@z.com"} {
		assert.Equal(t, a.Covers(address) || b.Covers(address), got.Covers(address), address)
	}

	assert.Equal(t, b, domain.DeliveredToFilter{}.Union(b))
}
