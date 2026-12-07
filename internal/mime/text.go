package mime

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	gomime "mime"
	"mime/quotedprintable"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset" // decodes the charsets mail uses besides UTF-8
	"golang.org/x/net/html"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// FetchedPart is a text part as the server sent it: still in its transfer encoding and
// charset. Data may be cut short when the part is large.
type FetchedPart struct {
	Part Part
	Data []byte
}

// ParseBody turns the fetched text parts of a message into its body: its own text,
// the quoted earlier mail, its attachments, and its HTML. The text comes from the
// HTML when there is one, because its markup shows the quotes, and from the plain text
// otherwise. The body's MessageID is left for the caller.
func ParseBody(structure Part, parts []FetchedPart) (domain.MessageBody, error) {
	var plain, htmlParts []string
	for _, p := range parts {
		text, err := decodePart(p)
		if err != nil {
			return domain.MessageBody{}, fmt.Errorf("decode part %v: %w", p.Part.Path, err)
		}

		if p.Part.MediaType == "text/html" {
			htmlParts = append(htmlParts, text)
		} else {
			plain = append(plain, text)
		}
	}

	body := domain.MessageBody{Attachments: structure.Attachments()}

	if len(htmlParts) > 0 {
		h := strings.Join(htmlParts, "\n")
		body.HTML = &h

		own, quoted := HTMLToText(h)
		ownText, ownQuoted := SplitQuoted(own)
		body.Text = ownText
		body.Quoted = joinNonEmpty(ownQuoted, quoted)

		if body.Text != "" || body.Quoted != "" || len(plain) == 0 {
			return body, nil
		}
	}

	body.Text, body.Quoted = SplitQuoted(strings.Join(plain, "\n"))

	return body, nil
}

// decodePart undoes a part's transfer encoding and turns its charset into UTF-8. A
// part cut short or with a broken encoding keeps what could be read; an unknown
// charset keeps the bytes as they are.
func decodePart(p FetchedPart) (string, error) {
	header := message.Header{}
	header.Set("Content-Type", gomime.FormatMediaType(p.Part.MediaType, p.Part.Params))
	if header.Get("Content-Type") == "" {
		header.Set("Content-Type", p.Part.MediaType)
	}

	if p.Part.Encoding != "" {
		header.Set("Content-Transfer-Encoding", p.Part.Encoding)
	}

	entity, err := message.New(header, bytes.NewReader(p.Data))
	if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		return "", fmt.Errorf("read part: %w", err)
	}

	data, err := io.ReadAll(entity.Body)
	if err != nil && len(data) == 0 && len(p.Data) > 0 {
		data = p.Data
	}

	return toValidUTF8(data), nil
}

func toValidUTF8(data []byte) string {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}

	return s
}

func joinNonEmpty(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}

	return strings.Join(kept, "\n\n")
}

// HTMLToText returns the text of an HTML document, with one line per block, split into
// the message's own words and the quoted earlier mail that the markup marks: a
// blockquote, a quote block of a known mail client, or a reply header after which the
// rest of the document is the earlier mail.
func HTMLToText(doc string) (own, quoted string) {
	var (
		w          = textWriter{}
		tokenizer  = html.NewTokenizer(strings.NewReader(doc))
		stack      []openElement
		skipDepth  int
		preDepth   int
		quoteDepth int
		restQuoted bool
	)

	for {
		tt := tokenizer.Next()
		switch tt {
		case html.ErrorToken:
			return w.own.text(), w.quoted.text()
		case html.TextToken:
			if skipDepth > 0 {
				continue
			}

			w.write(quoteDepth > 0 || restQuoted, string(tokenizer.Text()), preDepth > 0)
		case html.StartTagToken, html.SelfClosingTagToken:
			name, attrs := tagOf(tokenizer)
			if blockElements[name] {
				w.newline(quoteDepth > 0 || restQuoted)
			}

			if name == "br" {
				w.lineBreak(quoteDepth > 0 || restQuoted)
			}

			if restQuoted || startsRestQuoted(attrs) {
				restQuoted = true
			}

			if tt == html.SelfClosingTagToken || voidElements[name] {
				continue
			}

			el := openElement{name: name, quote: isQuoteElement(name, attrs), skip: skippedElements[name], pre: name == "pre"}
			stack = append(stack, el)
			if el.quote {
				quoteDepth++
			}

			if el.skip {
				skipDepth++
			}

			if el.pre {
				preDepth++
			}
		case html.EndTagToken:
			name, _ := tagOf(tokenizer)
			i := lastOpen(stack, name)
			if i < 0 {
				continue
			}

			for _, el := range stack[i:] {
				if el.quote {
					quoteDepth--
				}

				if el.skip {
					skipDepth--
				}

				if el.pre {
					preDepth--
				}
			}

			stack = stack[:i]
			if blockElements[name] {
				w.newline(quoteDepth > 0 || restQuoted)
			}
		case html.CommentToken, html.DoctypeToken:
		}
	}
}

type openElement struct {
	name  string
	quote bool
	skip  bool
	pre   bool
}

func lastOpen(stack []openElement, name string) int {
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i].name == name {
			return i
		}
	}

	return -1
}

func tagOf(z *html.Tokenizer) (string, map[string]string) {
	name, hasAttr := z.TagName()
	var attrs map[string]string
	for hasAttr {
		var key, val []byte
		key, val, hasAttr = z.TagAttr()
		if attrs == nil {
			attrs = map[string]string{}
		}

		attrs[string(key)] = string(val)
	}

	return string(name), attrs
}

// quoteClasses are the classes mail clients put on the element that holds the quoted
// mail, or on the "On ... wrote:" line above it.
var quoteClasses = []string{"gmail_quote", "gmail_attr", "yahoo_quoted", "moz-cite-prefix", "protonmail_quote"}

func isQuoteElement(name string, attrs map[string]string) bool {
	if name == "blockquote" {
		return true
	}

	for _, class := range strings.Fields(attrs["class"]) {
		for _, q := range quoteClasses {
			if strings.EqualFold(class, q) {
				return true
			}
		}
	}

	return false
}

// startsRestQuoted reports whether an element starts the reply header after which the
// rest of a document is the earlier mail.
func startsRestQuoted(attrs map[string]string) bool {
	id := attrs["id"]
	return id == "divRplyFwdMsg" || id == "appendonsend"
}

var blockElements = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true, "dd": true,
	"div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true,
	"h6": true, "header": true, "hr": true, "li": true, "main": true, "nav": true, "ol": true,
	"p": true, "pre": true, "section": true, "table": true, "td": true, "th": true, "tr": true,
	"ul": true,
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

var skippedElements = map[string]bool{
	"head": true, "script": true, "style": true, "title": true, "template": true, "noscript": true,
}

// textWriter collects the text of a document into the own and quoted text.
type textWriter struct {
	own    lineBuilder
	quoted lineBuilder
}

func (w *textWriter) target(quoted bool) *lineBuilder {
	if quoted {
		return &w.quoted
	}

	return &w.own
}

func (w *textWriter) write(quoted bool, text string, pre bool) {
	w.target(quoted).write(text, pre)
}

func (w *textWriter) newline(quoted bool) {
	w.target(quoted).endLine()
}

func (w *textWriter) lineBreak(quoted bool) {
	w.target(quoted).breakLine()
}

// lineBuilder joins text into lines, folding runs of white space into one space.
type lineBuilder struct {
	lines []string
	line  strings.Builder
	space bool
}

func (b *lineBuilder) write(text string, pre bool) {
	for _, r := range text {
		switch {
		case pre && r == '\n':
			b.breakLine()
		case r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\u00a0':
			b.space = b.line.Len() > 0
		default:
			if b.space {
				b.line.WriteByte(' ')
				b.space = false
			}

			b.line.WriteRune(r)
		}
	}
}

// endLine ends the current line unless it is empty.
func (b *lineBuilder) endLine() {
	if b.line.Len() > 0 {
		b.breakLine()
	}
}

// breakLine ends the current line, empty or not.
func (b *lineBuilder) breakLine() {
	b.lines = append(b.lines, b.line.String())
	b.line.Reset()
	b.space = false
}

// text returns the lines with no run of more than one empty line, and none at the
// start or end.
func (b *lineBuilder) text() string {
	b.endLine()

	var out []string
	blank := false
	for _, line := range b.lines {
		if line == "" {
			blank = len(out) > 0
			continue
		}

		if blank {
			out = append(out, "")
			blank = false
		}

		out = append(out, line)
	}

	return strings.Join(out, "\n")
}

// DecodeTransferEncoding undoes a part's Content-Transfer-Encoding, base64 or
// quoted-printable, while r is read. Other encodings pass through as they are.
func DecodeTransferEncoding(encoding string, r io.Reader) io.Reader {
	switch strings.ToLower(encoding) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, &spaceSkipper{r: r})
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	default:
		return r
	}
}

// spaceSkipper drops the white space base64 text is wrapped with.
type spaceSkipper struct {
	r io.Reader
}

func (s *spaceSkipper) Read(p []byte) (int, error) {
	for {
		n, err := s.r.Read(p)
		kept := 0
		for _, b := range p[:n] {
			switch b {
			case ' ', '\t', '\r', '\n':
			default:
				p[kept] = b
				kept++
			}
		}

		if kept > 0 || err != nil {
			return kept, err
		}
	}
}
