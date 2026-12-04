package config

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

var (
	ErrTableNotFound = errors.New("table not found")
	ErrTableExists   = errors.New("table already exists")
)

// Edit is one change to config.toml.
type Edit interface {
	apply(data []byte, doc *document) ([]byte, error)
}

// SetValue sets one key of the table [Section.ID], replacing its line or adding one
// after the table's last key.
type SetValue struct {
	Section string
	ID      string
	Key     string
	Value   any
}

// AddTable appends the table [Section.ID] at the end of the file.
type AddTable struct {
	Section string
	ID      string
	Values  []KeyValue
}

// RemoveTable cuts the table [Section.ID] and the comment lines right above it.
type RemoveTable struct {
	Section string
	ID      string
}

// RemoveKey removes the key of the table [Section.ID], with the comment lines right
// above it. A key the table does not have is left alone.
type RemoveKey struct {
	Section string
	ID      string
	Key     string
}

// KeyValue is one line of a new table.
type KeyValue struct {
	Key   string
	Value any
}

// Apply makes the edits in order and returns the new file. Lines an edit does not
// touch, comments included, stay byte for byte.
func Apply(data []byte, edits ...Edit) ([]byte, error) {
	for _, edit := range edits {
		doc, err := parse(data)
		if err != nil {
			return nil, err
		}

		data, err = edit.apply(data, doc)
		if err != nil {
			return nil, err
		}
	}

	return data, nil
}

func (e SetValue) apply(data []byte, doc *document) ([]byte, error) {
	t := doc.table(e.Section, e.ID)
	if t == nil {
		return nil, fmt.Errorf("%s: %w", tableName(e.Section, e.ID), ErrTableNotFound)
	}

	line, err := encodeKeyValue(e.Key, e.Value)
	if err != nil {
		return nil, err
	}

	if kv := t.keyValue(e.Key); kv != nil {
		return splice(data, kv.start, kv.end, line), nil
	}

	at := t.headerEnd
	if len(t.keys) > 0 {
		at = lineEnd(data, t.keys[len(t.keys)-1].end)
	}

	return splice(data, at, at, line+"\n"), nil
}

func (e AddTable) apply(data []byte, doc *document) ([]byte, error) {
	if doc.table(e.Section, e.ID) != nil {
		return nil, fmt.Errorf("%s: %w", tableName(e.Section, e.ID), ErrTableExists)
	}

	var b strings.Builder
	if len(data) > 0 {
		if !bytes.HasSuffix(data, []byte("\n")) {
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("[" + tableName(e.Section, e.ID) + "]\n")
	for _, kv := range e.Values {
		line, err := encodeKeyValue(kv.Key, kv.Value)
		if err != nil {
			return nil, err
		}
		b.WriteString(line + "\n")
	}

	return append(slices.Clone(data), b.String()...), nil
}

func (e RemoveTable) apply(data []byte, doc *document) ([]byte, error) {
	t := doc.table(e.Section, e.ID)
	if t == nil {
		return nil, fmt.Errorf("%s: %w", tableName(e.Section, e.ID), ErrTableNotFound)
	}

	start := t.start
	if t.end == len(data) {
		for start >= 2 && data[start-1] == '\n' && data[start-2] == '\n' {
			start--
		}
	}

	return splice(data, start, t.end, ""), nil
}

func (e RemoveKey) apply(data []byte, doc *document) ([]byte, error) {
	t := doc.table(e.Section, e.ID)
	if t == nil {
		return nil, fmt.Errorf("%s: %w", tableName(e.Section, e.ID), ErrTableNotFound)
	}

	kv := t.keyValue(e.Key)
	if kv == nil {
		return data, nil
	}

	start := commentStart(data, lineStart(data, kv.start))

	return splice(data, start, lineEnd(data, kv.end), ""), nil
}

type document struct {
	parser *unstable.Parser
	tables []table
}

type table struct {
	path      []string
	start     int
	header    int
	headerEnd int
	end       int
	idRange   unstable.Range
	keys      []keyValue
}

type keyValue struct {
	key   []string
	start int
	end   int
	raw   unstable.Range
}

func parse(data []byte) (*document, error) {
	parser := &unstable.Parser{KeepComments: true}
	parser.Reset(data)

	doc := &document{parser: parser, tables: []table{{}}}
	for parser.NextExpression() {
		expr := parser.Expression()

		switch expr.Kind {
		case unstable.Table, unstable.ArrayTable:
			path, first, last := keyPath(expr)
			header := lineStart(data, int(first.Offset))
			doc.tables = append(doc.tables, table{
				path:      path,
				header:    header,
				headerEnd: lineEnd(data, header),
				idRange:   last,
			})
		case unstable.KeyValue:
			path, _, _ := keyPath(expr)
			current := &doc.tables[len(doc.tables)-1]
			current.keys = append(current.keys, keyValue{
				key:   path,
				start: int(expr.Raw.Offset),
				end:   int(expr.Raw.Offset + expr.Raw.Length),
				raw:   expr.Raw,
			})
		}
	}

	if err := parser.Error(); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	for i := 1; i < len(doc.tables); i++ {
		doc.tables[i].start = commentStart(data, doc.tables[i].header)
	}

	for i := range doc.tables {
		doc.tables[i].end = len(data)
		if i+1 < len(doc.tables) {
			doc.tables[i].end = doc.tables[i+1].start
		}
	}

	return doc, nil
}

// keyPath returns the parts of an expression's key, and the ranges of its first and
// last part.
func keyPath(expr *unstable.Node) ([]string, unstable.Range, unstable.Range) {
	var (
		path        []string
		first, last unstable.Range
	)

	it := expr.Key()
	for it.Next() {
		node := it.Node()
		if len(path) == 0 {
			first = node.Raw
		}
		last = node.Raw
		path = append(path, string(node.Data))
	}

	return path, first, last
}

func (d *document) table(section, id string) *table {
	for i := range d.tables {
		if slices.Equal(d.tables[i].path, []string{section, id}) {
			return &d.tables[i]
		}
	}

	return nil
}

// position returns where section.id.key is written, or the table's ID in its header
// when key is empty or missing. It returns 0, 0 when the table is not written as a header.
func (d *document) position(section, id, key string) (int, int) {
	t := d.table(section, id)
	if t == nil {
		return 0, 0
	}

	if kv := t.keyValue(key); kv != nil {
		start := d.parser.Shape(kv.raw).Start
		return start.Line, start.Column
	}

	start := d.parser.Shape(t.idRange).Start

	return start.Line, start.Column
}

func (t *table) keyValue(key string) *keyValue {
	for i := range t.keys {
		if slices.Equal(t.keys[i].key, []string{key}) {
			return &t.keys[i]
		}
	}

	return nil
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func tableName(section, id string) string {
	return quoteKey(section) + "." + quoteKey(id)
}

func quoteKey(key string) string {
	if bareKey.MatchString(key) {
		return key
	}

	return strconv.Quote(key)
}

// encodeKeyValue writes key = value the way people write TOML by hand: basic strings
// in double quotes and arrays on one line.
func encodeKeyValue(key string, value any) (string, error) {
	encoded, err := encodeValue(value)
	if err != nil {
		return "", fmt.Errorf("encode %s: %w", key, err)
	}

	return quoteKey(key) + " = " + encoded, nil
}

func encodeValue(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return encodeString(v), nil
	case bool:
		return strconv.FormatBool(v), nil
	case int:
		return strconv.Itoa(v), nil
	case []string:
		items := make([]string, len(v))
		for i, item := range v {
			items[i] = encodeString(item)
		}

		return "[" + strings.Join(items, ", ") + "]", nil
	default:
		return "", fmt.Errorf("unsupported value type %T", value)
	}
}

// sameValue reports whether two values would be written the same, so a nil list and an
// empty one are equal.
func sameValue(a, b any) bool {
	encodedA, errA := encodeValue(a)
	encodedB, errB := encodeValue(b)

	return errA == nil && errB == nil && encodedA == encodedB
}

// isEmpty reports whether a value is the zero of its type, which a put leaves out of the
// file.
func isEmpty(value any) bool {
	switch v := value.(type) {
	case string:
		return v == ""
	case bool:
		return !v
	case int:
		return v == 0
	case []string:
		return len(v) == 0
	default:
		return false
	}
}

func encodeString(s string) string {
	var b strings.Builder
	b.WriteByte('"')

	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
				continue
			}
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String()
}

func splice(data []byte, start, end int, text string) []byte {
	out := make([]byte, 0, len(data)-(end-start)+len(text))
	out = append(out, data[:start]...)
	out = append(out, text...)

	return append(out, data[end:]...)
}

func lineStart(data []byte, offset int) int {
	return bytes.LastIndexByte(data[:offset], '\n') + 1
}

func lineEnd(data []byte, offset int) int {
	i := bytes.IndexByte(data[offset:], '\n')
	if i < 0 {
		return len(data)
	}

	return offset + i + 1
}

// commentStart moves up from a table header over the comment lines right above it.
func commentStart(data []byte, header int) int {
	start := header
	for start > 0 {
		prev := lineStart(data, start-1)
		if !bytes.HasPrefix(bytes.TrimSpace(data[prev:start]), []byte("#")) {
			break
		}
		start = prev
	}

	return start
}
