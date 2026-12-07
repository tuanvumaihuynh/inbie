package mime_test

import (
	"bufio"
	"bytes"
	"io"
	gomime "mime"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-message/textproto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

func ptr[T any](v T) *T {
	return &v
}

func TestParseHeader(t *testing.T) {
	sent := time.Date(2026, 12, 3, 9, 41, 0, 0, time.FixedZone("CET", 3600))

	tests := []struct {
		name     string
		envelope mime.Envelope
		fields   string
		want     domain.Message
	}{
		{
			name: "every field",
			envelope: mime.Envelope{
				Date:      sent,
				Subject:   "Re: License renewal",
				From:      []mime.Address{{Name: "Lena Hoffmann", Email: "Lena@NordicStudio.co"}},
				To:        []mime.Address{{Email: "ana@stint.dev"}, {Name: "", Email: ""}},
				Cc:        []mime.Address{{Name: " Ops ", Email: "ops@stint.dev"}},
				Bcc:       []mime.Address{{Email: "me@stint.dev"}},
				InReplyTo: []string{"a1@stint.dev"},
				MessageID: "b2@nordicstudio.co",
			},
			fields: "References: <a0@stint.dev>\r\n <a1@stint.dev>\r\n" +
				"Delivered-To: ana@gmail.com\r\n" +
				"Delivered-To: Support@Stint.dev\r\n" +
				"X-Original-To: other@stint.dev\r\n\r\n",
			want: domain.Message{
				MessageIDHeader: ptr("b2@nordicstudio.co"),
				InReplyTo:       ptr("a1@stint.dev"),
				References:      []string{"a0@stint.dev", "a1@stint.dev"},
				Subject:         "Re: License renewal",
				Addresses: []domain.Address{
					{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
					{Kind: domain.AddressKindTo, Email: "ana@stint.dev"},
					{Kind: domain.AddressKindCc, Email: "ops@stint.dev", Name: "Ops"},
					{Kind: domain.AddressKindBcc, Email: "me@stint.dev"},
					{Kind: domain.AddressKindDeliveredTo, Email: "support@stint.dev"},
				},
				SentAt: ptr(sent.UTC()),
			},
		},
		{
			name: "x-original-to without delivered-to",
			envelope: mime.Envelope{
				Subject: "Hi",
				To:      []mime.Address{{Email: "hello@stint.dev"}},
			},
			fields: "X-Original-To: <support@stint.dev>\r\n",
			want: domain.Message{
				Subject: "Hi",
				Addresses: []domain.Address{
					{Kind: domain.AddressKindTo, Email: "hello@stint.dev"},
					{Kind: domain.AddressKindDeliveredTo, Email: "support@stint.dev"},
				},
			},
		},
		{
			name:     "first to without either",
			envelope: mime.Envelope{To: []mime.Address{{Email: "Hello@Stint.dev"}, {Email: "b@stint.dev"}}},
			want: domain.Message{
				Addresses: []domain.Address{
					{Kind: domain.AddressKindTo, Email: "hello@stint.dev"},
					{Kind: domain.AddressKindTo, Email: "b@stint.dev"},
					{Kind: domain.AddressKindDeliveredTo, Email: "hello@stint.dev"},
				},
			},
		},
		{
			name:     "broken references and delivered-to are skipped",
			envelope: mime.Envelope{Subject: "x"},
			fields:   "References: not an id\r\nDelivered-To: nobody\r\n",
			want:     domain.Message{Subject: "x"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mime.ParseHeader(tt.envelope, []byte(tt.fields))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPartTextPartsAndAttachments(t *testing.T) {
	tests := []struct {
		name            string
		fixture         string
		wantText        [][]int
		wantAttachments []string
	}{
		{name: "alternative", fixture: "gmail_reply.eml", wantText: [][]int{{1}, {2}}},
		{name: "single html part", fixture: "outlook_reply.eml", wantText: [][]int{{1}}},
		{
			name:            "mixed with related and files",
			fixture:         "mixed_attachments.eml",
			wantText:        [][]int{{1, 1, 1}, {1, 1, 2}},
			wantAttachments: []string{"receipt-2026.pdf", "notes.txt"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			structure, _ := loadFixture(t, tt.fixture)

			var paths [][]int
			for _, p := range structure.TextParts() {
				paths = append(paths, p.Path)
			}

			assert.Equal(t, tt.wantText, paths)
			assert.Equal(t, tt.wantAttachments, domain.MessageBody{Attachments: structure.Attachments()}.AttachmentNames())
			assert.Equal(t, len(tt.wantAttachments) > 0, structure.HasAttachments())
		})
	}
}

func TestPartAttachments(t *testing.T) {
	structure, _ := loadFixture(t, "mixed_attachments.eml")

	assert.Equal(t, []domain.Attachment{
		{Part: "1.2", Name: "logo.png", MIMEType: "image/png", Size: structure.Parts[0].Parts[1].Size * 57 / 78, ContentID: new("logo"), Inline: true},
		{Part: "2", Name: "receipt-2026.pdf", MIMEType: "application/pdf", Size: structure.Parts[1].Size * 57 / 78},
		{Part: "3", Name: "notes.txt", MIMEType: "text/plain", Size: structure.Parts[2].Size},
	}, structure.Attachments())

	found, ok := structure.Find([]int{1, 2})
	require.True(t, ok)
	assert.Equal(t, "logo", found.ContentID)

	_, ok = structure.Find([]int{1})
	assert.False(t, ok, "a multipart is no part to fetch")
}

func TestParsePartNumber(t *testing.T) {
	for _, tt := range []struct {
		number string
		want   []int
		ok     bool
	}{
		{number: "1", want: []int{1}, ok: true},
		{number: "1.2.10", want: []int{1, 2, 10}, ok: true},
		{number: "", ok: false},
		{number: "0", ok: false},
		{number: "1..2", ok: false},
		{number: "01", ok: false},
		{number: "1.x", ok: false},
		{number: "../etc", ok: false},
	} {
		got, ok := mime.ParsePartNumber(tt.number)
		assert.Equal(t, tt.ok, ok, tt.number)
		assert.Equal(t, tt.want, got, tt.number)
	}
}

func TestDecodeTransferEncoding(t *testing.T) {
	for _, tt := range []struct {
		encoding string
		in       string
		want     string
	}{
		{encoding: "base64", in: "aGVs\r\nbG8g\r\n d29y bGQ=\r\n", want: "hello world"},
		{encoding: "BASE64", in: "aGk=", want: "hi"},
		{encoding: "quoted-printable", in: "caf=C3=A9 =\r\nau lait", want: "café au lait"},
		{encoding: "7bit", in: "plain", want: "plain"},
		{encoding: "", in: "plain", want: "plain"},
	} {
		got, err := io.ReadAll(mime.DecodeTransferEncoding(tt.encoding, strings.NewReader(tt.in)))
		require.NoError(t, err)
		assert.Equal(t, tt.want, string(got), tt.encoding)
	}
}

func TestPartHasAttachmentsSinglePart(t *testing.T) {
	assert.True(t, mime.Part{Path: []int{1}, MediaType: "application/pdf"}.HasAttachments())
	assert.False(t, mime.Part{Path: []int{1}, MediaType: "text/plain"}.HasAttachments())
	assert.True(t, mime.Part{Path: []int{1}, MediaType: "text/plain", Disposition: "attachment", Filename: "a.txt"}.HasAttachments())
}

// loadFixture reads a message from testdata and returns its structure, as an IMAP
// server describes it, and the raw body of each single part by its path.
func loadFixture(t *testing.T, name string) (mime.Part, map[string][]byte) {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	raw = bytes.ReplaceAll(raw, []byte("\n"), []byte("\r\n"))

	bodies := map[string][]byte{}
	r := bufio.NewReader(bytes.NewReader(raw))
	header, err := textproto.ReadHeader(r)
	require.NoError(t, err)

	part := readPart(t, header, r, []int{1}, true, bodies)

	return part, bodies
}

func readPart(t *testing.T, header textproto.Header, body io.Reader, path []int, top bool, bodies map[string][]byte) mime.Part {
	t.Helper()

	mediaType, params, err := gomime.ParseMediaType(header.Get("Content-Type"))
	if err != nil {
		mediaType, params = "text/plain", map[string]string{"charset": "us-ascii"}
	}

	part := mime.Part{
		Path:      path,
		MediaType: mediaType,
		Params:    params,
		Encoding:  strings.ToLower(header.Get("Content-Transfer-Encoding")),
	}

	if disposition, dparams, err := gomime.ParseMediaType(header.Get("Content-Disposition")); err == nil {
		part.Disposition = disposition
		part.Filename = dparams["filename"]
	}

	if part.Filename == "" {
		part.Filename = params["name"]
	}

	part.ContentID = strings.Trim(header.Get("Content-ID"), "<>")

	if !strings.HasPrefix(mediaType, "multipart/") {
		data, err := io.ReadAll(body)
		require.NoError(t, err)

		part.Size = int64(len(data))
		bodies[pathKey(path)] = data

		return part
	}

	mr := textproto.NewMultipartReader(body, params["boundary"])
	for i := 1; ; i++ {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}

		require.NoError(t, err)

		childPath := append(append([]int{}, path...), i)
		if top {
			childPath = []int{i}
		}

		part.Parts = append(part.Parts, readPart(t, p.Header, p, childPath, false, bodies))
	}

	if top {
		part.Path = nil
	}

	return part
}

func pathKey(path []int) string {
	var b strings.Builder
	for i, n := range path {
		if i > 0 {
			b.WriteByte('.')
		}

		b.WriteString(string(rune('0' + n)))
	}

	return b.String()
}
