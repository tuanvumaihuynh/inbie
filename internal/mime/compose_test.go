package mime_test

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-message/mail"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

func TestCompose(t *testing.T) {
	inReplyTo := "lunch-1@stint.dev"
	date := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	body := "Chào Bo,\n\nSee you at noon. " + strings.Repeat("long line ", 20) + "\nAna"

	raw, err := mime.Compose(mime.ComposeParams{
		From:       domain.Address{Name: "Ana Lê", Email: "ana@stint.dev"},
		To:         []domain.Address{{Name: "Bo", Email: "bo@stint.dev"}},
		Cc:         []domain.Address{{Email: "cy@stint.dev"}},
		Subject:    "Re: Bữa trưa",
		Body:       body,
		Date:       date,
		MessageID:  "out-1@stint.dev",
		InReplyTo:  &inReplyTo,
		References: []string{"plan-1@stint.dev", "lunch-1@stint.dev"},
	})
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "\n\n", "lines end in CRLF")
	for line := range strings.SplitSeq(string(raw), "\r\n") {
		assert.LessOrEqual(t, len(line), 998, "no line is longer than SMTP allows")
	}

	r, err := mail.CreateReader(bytes.NewReader(raw))
	require.NoError(t, err)

	subject, err := r.Header.Subject()
	require.NoError(t, err)
	assert.Equal(t, "Re: Bữa trưa", subject)

	from, err := r.Header.AddressList("From")
	require.NoError(t, err)
	assert.Equal(t, []*mail.Address{{Name: "Ana Lê", Address: "ana@stint.dev"}}, from)

	cc, err := r.Header.AddressList("Cc")
	require.NoError(t, err)
	assert.Equal(t, []*mail.Address{{Address: "cy@stint.dev"}}, cc)

	id, err := r.Header.MessageID()
	require.NoError(t, err)
	assert.Equal(t, "out-1@stint.dev", id)

	refs, err := r.Header.MsgIDList("References")
	require.NoError(t, err)
	assert.Equal(t, []string{"plan-1@stint.dev", "lunch-1@stint.dev"}, refs)

	replyTo, err := r.Header.MsgIDList("In-Reply-To")
	require.NoError(t, err)
	assert.Equal(t, []string{"lunch-1@stint.dev"}, replyTo)

	got, err := r.Header.Date()
	require.NoError(t, err)
	assert.True(t, date.Equal(got))

	contentType, params, err := r.Header.ContentType()
	require.NoError(t, err)
	assert.Equal(t, "text/plain", contentType)
	assert.Equal(t, "utf-8", params["charset"])

	part, err := r.NextPart()
	require.NoError(t, err)
	text, err := io.ReadAll(part.Body)
	require.NoError(t, err)
	assert.Equal(t, strings.ReplaceAll(body, "\n", "\r\n"), string(text))
}

func TestComposeNewMessage(t *testing.T) {
	raw, err := mime.Compose(mime.ComposeParams{
		From:      domain.Address{Email: "ana@stint.dev"},
		To:        []domain.Address{{Email: "bo@stint.dev"}},
		Subject:   "Hi",
		Body:      "Hello",
		Date:      time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
		MessageID: "out-2@stint.dev",
	})
	require.NoError(t, err)

	s := string(raw)
	assert.NotContains(t, s, "In-Reply-To")
	assert.NotContains(t, s, "References")
	assert.NotContains(t, s, "Cc:")
}

func TestNewMessageID(t *testing.T) {
	a, err := mime.NewMessageID("ana@stint.dev")
	require.NoError(t, err)
	b, err := mime.NewMessageID("ana@stint.dev")
	require.NoError(t, err)

	assert.Regexp(t, `^[0-9a-f]{32}@stint\.dev$`, a)
	assert.NotEqual(t, a, b)

	c, err := mime.NewMessageID("ana")
	require.NoError(t, err)
	assert.Regexp(t, `@inbie\.local$`, c)
}
