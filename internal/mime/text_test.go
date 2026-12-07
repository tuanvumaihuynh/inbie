package mime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

func TestParseBody(t *testing.T) {
	tests := []struct {
		fixture         string
		wantText        string
		wantQuoted      string
		wantAttachments []string
		wantHTML        bool
	}{
		{
			fixture:    "gmail_reply.eml",
			wantText:   "Sounds good, renew it for two years.",
			wantQuoted: "On Wed, Dec 3, 2026 at 9:41\u202fAM Ana <ana@stint.dev> wrote:\nShould we renew the license?\nIt ends in January.",
			wantHTML:   true,
		},
		{
			fixture:    "apple_reply.eml",
			wantText:   "Merci, le résumé est parfait.",
			wantQuoted: "Le 3 déc. 2026 à 10:00, Lena a écrit :\nVoici mon résumé.",
			wantHTML:   true,
		},
		{
			fixture:    "outlook_reply.eml",
			wantText:   "Paid today.",
			wantQuoted: "From: Ana\nSent: Wednesday\nPlease pay invoice 48213.",
			wantHTML:   true,
		},
		{
			fixture:    "plain_latin1.eml",
			wantText:   "Grüße, der Termin passt.",
			wantQuoted: "-----Original Message-----\nFrom: Ana\nSent: Monday\nSubject: Termin\n\nPasst Dienstag?",
		},
		{
			fixture:         "mixed_attachments.eml",
			wantText:        "Receipt for your payment.",
			wantAttachments: []string{"receipt-2026.pdf", "notes.txt"},
			wantHTML:        true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			structure, bodies := loadFixture(t, tt.fixture)

			var parts []mime.FetchedPart
			for _, p := range structure.TextParts() {
				parts = append(parts, mime.FetchedPart{Part: p, Data: bodies[pathKey(p.Path)]})
			}

			body, err := mime.ParseBody(structure, parts)
			require.NoError(t, err)
			assert.Equal(t, tt.wantText, body.Text)
			assert.Equal(t, tt.wantQuoted, body.Quoted)
			assert.Equal(t, tt.wantAttachments, body.AttachmentNames())
			assert.Equal(t, tt.wantHTML, body.HTML != nil)
		})
	}
}

func TestParseBodyPlainWhenHTMLIsEmpty(t *testing.T) {
	structure := mime.Part{MediaType: "multipart/alternative", Parts: []mime.Part{
		{Path: []int{1}, MediaType: "text/plain", Params: map[string]string{"charset": "utf-8"}},
		{Path: []int{2}, MediaType: "text/html", Params: map[string]string{"charset": "utf-8"}},
	}}

	body, err := mime.ParseBody(structure, []mime.FetchedPart{
		{Part: structure.Parts[0], Data: []byte("Only plain words")},
		{Part: structure.Parts[1], Data: []byte(`<img src="x.png">`)},
	})
	require.NoError(t, err)
	assert.Equal(t, "Only plain words", body.Text)
	assert.NotNil(t, body.HTML)
}

func TestParseBodyBrokenEncodingKeepsWhatItCan(t *testing.T) {
	part := mime.Part{Path: []int{1}, MediaType: "text/plain", Params: map[string]string{"charset": "x-unknown"}, Encoding: "base64"}

	body, err := mime.ParseBody(part, []mime.FetchedPart{{Part: part, Data: []byte("aGVsbG8gd29ybGQ=")}})
	require.NoError(t, err)
	assert.Equal(t, "hello world", body.Text)

	part.Encoding = "x-weird"
	body, err = mime.ParseBody(part, []mime.FetchedPart{{Part: part, Data: []byte("raw words")}})
	require.NoError(t, err)
	assert.Equal(t, "raw words", body.Text)
}

func TestHTMLToText(t *testing.T) {
	tests := []struct {
		name       string
		html       string
		wantOwn    string
		wantQuoted string
	}{
		{
			name:    "blocks become lines and inline text joins",
			html:    "<div>Hello <b>Lena</b>,</div><p>  the   invoice\nis paid.</p><ul><li>one</li><li>two</li></ul>",
			wantOwn: "Hello Lena,\nthe invoice is paid.\none\ntwo",
		},
		{
			name:    "script style and head are dropped, entities decoded",
			html:    "<html><head><title>T</title><style>.a{}</style></head><body>Tom &amp; Jerry&nbsp;&lt;3<script>x()</script></body></html>",
			wantOwn: "Tom & Jerry <3",
		},
		{
			name:    "br breaks and empty lines fold",
			html:    "one<br>two<br><br><br><br>three",
			wantOwn: "one\ntwo\n\nthree",
		},
		{
			name:       "nested blockquotes are quoted once",
			html:       "Yes.<blockquote>No?<blockquote>Maybe.</blockquote>Sure?</blockquote>After",
			wantOwn:    "Yes.\nAfter",
			wantQuoted: "No?\nMaybe.\nSure?",
		},
		{
			name:       "unclosed tags inside a quote end with it",
			html:       "<div class=\"gmail_quote\"><p>quoted <b>bold</div>mine",
			wantOwn:    "mine",
			wantQuoted: "quoted bold",
		},
		{
			name:       "reply header quotes the rest",
			html:       "<p>Done.</p><div id=\"divRplyFwdMsg\">From: Ana</div><p>Earlier</p>",
			wantOwn:    "Done.",
			wantQuoted: "From: Ana\nEarlier",
		},
		{
			name:    "pre keeps its lines",
			html:    "<pre>a  b\nc</pre>",
			wantOwn: "a b\nc",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own, quoted := mime.HTMLToText(tt.html)
			assert.Equal(t, tt.wantOwn, own)
			assert.Equal(t, tt.wantQuoted, quoted)
		})
	}
}
