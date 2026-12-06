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

// SetValue sets one key of the table [Section.ID], replacing its value or adding a line
// after the table's last key. A list written over several lines keeps that layout: the
// items it keeps stay on their lines with their comments, and new items go on new lines.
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

// RemoveTable cuts the table [Section.ID] from the comment lines right above its header
// to the end of its last key's line. Comments after that stay.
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

	kv := t.keyValue(e.Key)
	if list, ok := e.Value.([]string); ok && kv != nil && kv.array != nil && kv.array.multiline(data) {
		return splice(data, kv.array.open, kv.array.close+1, kv.array.rewrite(data, list)), nil
	}

	line, err := encodeKeyValue(e.Key, e.Value)
	if err != nil {
		return nil, err
	}

	if kv != nil {
		return splice(data, kv.start, kv.end, line), nil
	}

	at := t.headerEnd
	if len(t.keys) > 0 {
		at = lineEnd(data, t.keys[len(t.keys)-1].end)
	}

	return insertLine(data, at, line), nil
}

func (e AddTable) apply(data []byte, doc *document) ([]byte, error) {
	if doc.table(e.Section, e.ID) != nil {
		return nil, fmt.Errorf("%s: %w", tableName(e.Section, e.ID), ErrTableExists)
	}

	nl := lineBreak(data)

	var b strings.Builder
	if len(data) > 0 {
		if !bytes.HasSuffix(data, []byte("\n")) {
			b.WriteString(nl)
		}
		b.WriteString(nl)
	}

	b.WriteString("[" + tableName(e.Section, e.ID) + "]" + nl)
	for _, kv := range e.Values {
		line, err := encodeKeyValue(kv.Key, kv.Value)
		if err != nil {
			return nil, err
		}
		b.WriteString(line + nl)
	}

	return append(slices.Clone(data), b.String()...), nil
}

func (e RemoveTable) apply(data []byte, doc *document) ([]byte, error) {
	t := doc.table(e.Section, e.ID)
	if t == nil {
		return nil, fmt.Errorf("%s: %w", tableName(e.Section, e.ID), ErrTableNotFound)
	}

	// Blank lines around the cut collapse, so one blank line still separates what came
	// before from what follows, and the file does not end in blank lines.
	start, end := t.start, t.end
	switch {
	case isBlank(data[end:]):
		end = len(data)
		for start > 0 && isBlank(data[lineStart(data, start-1):start]) {
			start = lineStart(data, start-1)
		}
	case start == 0 || isBlank(data[lineStart(data, start-1):start]):
		for end < len(data) && isBlank(data[end:lineEnd(data, end)]) {
			end = lineEnd(data, end)
		}
	}

	return splice(data, start, end, ""), nil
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

	start := doc.commentStart(data, lineStart(data, kv.start))

	return splice(data, start, lineEnd(data, kv.end), ""), nil
}

type document struct {
	parser      *unstable.Parser
	tables      []table
	keys        []keyRef
	inlineRules []inlineRule

	// inlineSections holds the sections written as an inline table, by line.
	inlineSections map[string]int

	// commentLines holds the start of each line that is only a comment, as the parser
	// sees it, so text inside a multi-line string is never taken for one.
	commentLines map[int]bool
}

type table struct {
	path       []string
	arrayTable bool
	start      int
	header     int
	headerEnd  int
	end        int
	idRange    unstable.Range
	keys       []keyValue
}

type keyValue struct {
	key   []string
	start int
	end   int
	raw   unstable.Range
	array *array
}

// keyRef is one key as written, a table header or the key of a key-value, with its full
// path from the top of the file. The parts before index from come from the table header;
// ranges holds the rest.
type keyRef struct {
	path   []string
	from   int
	ranges []unstable.Range
	header bool
}

// inlineRule is a rule written as dotted keys or an inline table, not under a header of
// its own.
type inlineRule struct {
	section string
	id      string
	line    int
}

// array is a list of strings as written: the offsets of its brackets, its items, and the
// indentation of its key's line.
type array struct {
	indent string
	open   int
	close  int
	items  []arrayItem
}

type arrayItem struct {
	value string
	start int
	end   int
}

func parse(data []byte) (*document, error) {
	parser := &unstable.Parser{KeepComments: true}
	parser.Reset(data)

	doc := &document{
		parser:         parser,
		tables:         []table{{}},
		commentLines:   map[int]bool{},
		inlineSections: map[string]int{},
	}
	for parser.NextExpression() {
		expr := parser.Expression()

		switch expr.Kind {
		case unstable.Comment:
			start := int(expr.Raw.Offset)
			if line := lineStart(data, start); isBlank(data[line:start]) {
				doc.commentLines[line] = true
			}
		case unstable.Table, unstable.ArrayTable:
			path, ranges := keyParts(expr)
			header := lineStart(data, int(ranges[0].Offset))
			doc.tables = append(doc.tables, table{
				path:       path,
				arrayTable: expr.Kind == unstable.ArrayTable,
				header:     header,
				headerEnd:  lineEnd(data, header),
				idRange:    ranges[len(ranges)-1],
			})
			doc.keys = append(doc.keys, keyRef{path: path, ranges: ranges, header: true})
		case unstable.KeyValue:
			path, ranges := keyParts(expr)
			current := &doc.tables[len(doc.tables)-1]
			current.keys = append(current.keys, keyValue{
				key:   path,
				start: int(expr.Raw.Offset),
				end:   int(expr.Raw.Offset + expr.Raw.Length),
				raw:   expr.Raw,
				array: parseArray(data, expr, ranges[len(ranges)-1]),
			})

			full := append(slices.Clone(current.path), path...)
			doc.addKey(full, len(current.path), ranges, expr.Value())
		}
	}

	if err := parser.Error(); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	for i := 1; i < len(doc.tables); i++ {
		t := &doc.tables[i]
		t.start = doc.commentStart(data, t.header)
		t.end = t.headerEnd
		if len(t.keys) > 0 {
			t.end = lineEnd(data, t.keys[len(t.keys)-1].end)
		}
	}

	return doc, nil
}

// addKey records a key and, when its value is an inline table, the keys inside it. A key
// that writes a rule's ID itself, rather than under the rule's header, marks the rule as
// written as dotted keys or an inline table.
func (d *document) addKey(path []string, from int, ranges []unstable.Range, value *unstable.Node) {
	d.keys = append(d.keys, keyRef{path: path, from: from, ranges: ranges})

	if from <= 1 && len(path) >= 2 {
		line, _ := d.start(ranges[1-from])
		d.inlineRules = append(d.inlineRules, inlineRule{section: path[0], id: path[1], line: line})
	}

	if from == 0 && len(path) == 1 && value != nil && value.Kind == unstable.InlineTable {
		line, _ := d.start(ranges[0])
		d.inlineSections[path[0]] = line
	}

	if value == nil || value.Kind != unstable.InlineTable {
		return
	}

	it := value.Children()
	for it.Next() {
		child := it.Node()
		if child.Kind != unstable.KeyValue {
			continue
		}

		childPath, childRanges := keyParts(child)
		d.addKey(append(slices.Clone(path), childPath...), len(path), childRanges, child.Value())
	}
}

// keyParts returns the parts of an expression's key and the range of each.
func keyParts(expr *unstable.Node) ([]string, []unstable.Range) {
	var (
		path   []string
		ranges []unstable.Range
	)

	it := expr.Key()
	for it.Next() {
		node := it.Node()
		path = append(path, string(node.Data))
		ranges = append(ranges, node.Raw)
	}

	return path, ranges
}

// parseArray returns the list a key-value holds, or nil when its value is not a list of
// strings.
func parseArray(data []byte, expr *unstable.Node, key unstable.Range) *array {
	value := expr.Value()
	if value == nil || value.Kind != unstable.Array {
		return nil
	}

	start := int(expr.Raw.Offset)
	end := int(expr.Raw.Offset + expr.Raw.Length)
	keyEnd := int(key.Offset + key.Length)

	equals := bytes.IndexByte(data[keyEnd:end], '=')
	if equals < 0 {
		return nil
	}

	open := bytes.IndexByte(data[keyEnd+equals:end], '[')
	if open < 0 || data[end-1] != ']' {
		return nil
	}

	a := &array{
		indent: string(data[lineStart(data, start):start]),
		open:   keyEnd + equals + open,
		close:  end - 1,
	}

	it := value.Children()
	for it.Next() {
		item := it.Node()

		switch item.Kind {
		case unstable.Comment:
		case unstable.String:
			a.items = append(a.items, arrayItem{
				value: string(item.Data),
				start: int(item.Raw.Offset),
				end:   int(item.Raw.Offset + item.Raw.Length),
			})
		default:
			return nil
		}
	}

	return a
}

func (a *array) multiline(data []byte) bool {
	return bytes.IndexByte(data[a.open:a.close], '\n') >= 0
}

// rewrite writes list one item per line. An item that was in the list already keeps its
// text, its trailing comment, and the comment lines above it; an item that is dropped
// takes them along. The opening bracket's line and the comment lines before the closing
// one stay. Commas are written anew, so one on a line of its own is dropped.
func (a *array) rewrite(data []byte, list []string) string {
	type piece struct {
		lead string
		text string
		used bool
	}

	nl := lineBreak(data)
	indent := ""
	pieces := make([]piece, len(a.items))

	for i, item := range a.items {
		gapStart := a.open + 1
		if i > 0 {
			gapStart = a.items[i-1].end
		}

		if br := bytes.IndexByte(data[gapStart:item.start], '\n'); br >= 0 {
			ls := lineStart(data, item.start)
			pieces[i].lead = commentLines(data, gapStart+br+1, ls, nl)
			if indent == "" && isBlank(data[ls:item.start]) {
				indent = string(data[ls:item.start])
			}
		}

		next := a.close
		if i+1 < len(a.items) {
			next = a.items[i+1].start
		}

		end := next
		if br := bytes.IndexByte(data[item.end:next], '\n'); br >= 0 {
			end = item.end + br
		}

		pieces[i].text = string(data[item.start:item.end]) + "," + trailingComment(data[item.end:end])
	}

	if indent == "" {
		indent = a.indent + "  "
	}

	firstStart := a.close
	if len(a.items) > 0 {
		firstStart = a.items[0].start
	}

	opening := "["
	if br := bytes.IndexByte(data[a.open:firstStart], '\n'); br >= 0 {
		opening = strings.TrimRight(string(data[a.open:a.open+br]), " \t\r")
	}

	lastEnd := a.open
	if len(a.items) > 0 {
		lastEnd = a.items[len(a.items)-1].end
	}

	tail, closing := "", a.indent+"]"
	if br := bytes.IndexByte(data[lastEnd:a.close], '\n'); br >= 0 {
		closeLine := lineStart(data, a.close)
		tail = commentLines(data, lastEnd+br+1, closeLine, nl)
		closing = leadingSpace(data[closeLine:a.close]) + "]"
	}

	var b strings.Builder
	b.WriteString(opening + nl)

	if len(a.items) == 0 {
		b.WriteString(tail)
		tail = ""
	}

	for _, value := range list {
		i := -1
		for j, item := range a.items {
			if item.value == value && !pieces[j].used {
				i = j
				break
			}
		}

		if i < 0 {
			b.WriteString(indent + encodeString(value) + "," + nl)
			continue
		}

		pieces[i].used = true
		b.WriteString(pieces[i].lead + indent + pieces[i].text + nl)
	}

	b.WriteString(tail + closing)

	return b.String()
}

// commentLines returns the lines of data[from:to], which ends at a line start, as they
// stand in a rewritten list: comments keep their indentation, blank lines stay, and
// commas go.
func commentLines(data []byte, from, to int, nl string) string {
	var b strings.Builder
	for start := from; start < to; start = lineEnd(data, start) {
		line := data[start:lineEnd(data, start)]

		if hash := bytes.IndexByte(line, '#'); hash >= 0 {
			b.WriteString(leadingSpace(line) + strings.TrimRight(string(line[hash:]), " \t\r\n") + nl)
			continue
		}

		if isBlank(line) {
			b.WriteString(nl)
		}
	}

	return b.String()
}

// trailingComment returns the comment in the text after a list item on its line, with
// the space before it, or nothing when there is none.
func trailingComment(text []byte) string {
	hash := bytes.IndexByte(text, '#')
	if hash < 0 {
		return ""
	}

	space := strings.ReplaceAll(string(text[:hash]), ",", "")
	if space == "" {
		space = " "
	}

	return space + strings.TrimRight(string(text[hash:]), " \t\r")
}

func leadingSpace(text []byte) string {
	return string(text[:len(text)-len(bytes.TrimLeft(text, " \t"))])
}

func (d *document) table(section, id string) *table {
	for i := range d.tables {
		if slices.Equal(d.tables[i].path, []string{section, id}) {
			return &d.tables[i]
		}
	}

	return nil
}

// inlineRule returns the line where the rule section.id is written as dotted keys or an
// inline table.
func (d *document) inlineRule(section, id string) (int, bool) {
	for _, rule := range d.inlineRules {
		if rule.section == section && rule.id == id {
			return rule.line, true
		}
	}

	return 0, false
}

// position returns where section.id.key is written, or the table's ID in its header
// when key is empty or missing. It returns 0, 0 when the table is not written as a header.
func (d *document) position(section, id, key string) (int, int) {
	t := d.table(section, id)
	if t == nil {
		return 0, 0
	}

	if kv := t.keyValue(key); kv != nil {
		return d.start(kv.raw)
	}

	return d.start(t.idRange)
}

// keyPosition returns where the top-level key starts, or 0, 0 when the file has none.
func (d *document) keyPosition(key string) (int, int) {
	for _, k := range d.keys {
		if !k.header && slices.Equal(k.path, []string{key}) {
			return d.start(k.ranges[0])
		}
	}

	return 0, 0
}

// start returns the 1-based line and column where r begins.
func (d *document) start(r unstable.Range) (int, int) {
	start := d.parser.Shape(r).Start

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

// insertLine inserts line at offset at, which is the start of a line or the end of the
// file, and ends it with the file's line break. A last line with no break gets one first.
func insertLine(data []byte, at int, line string) []byte {
	nl := lineBreak(data)

	text := line + nl
	if at == len(data) && at > 0 && data[at-1] != '\n' {
		text = nl + text
	}

	return splice(data, at, at, text)
}

// lineBreak returns the file's line break: CRLF when its first line ends with one.
func lineBreak(data []byte) string {
	i := bytes.IndexByte(data, '\n')
	if i > 0 && data[i-1] == '\r' {
		return "\r\n"
	}

	return "\n"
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

func isBlank(text []byte) bool {
	return len(bytes.TrimSpace(text)) == 0
}

// commentStart moves up from a line over the comment lines right above it.
func (d *document) commentStart(data []byte, line int) int {
	start := line
	for start > 0 {
		prev := lineStart(data, start-1)
		if !d.commentLines[prev] {
			break
		}
		start = prev
	}

	return start
}
