package config

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Load decodes config.toml and checks it. It returns every problem at once. An empty
// document is an empty config.
func Load(data []byte) (Config, []Problem) {
	doc, parseErr := parse(data)

	var keyProblems []Problem
	if parseErr == nil {
		keyProblems = checkKeyNames(doc)
	}

	var cfg Config
	decoder := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		if parseErr == nil && isDuplicate(err) {
			if duplicates := checkDuplicates(doc); coversDecodeError(duplicates, err) {
				return Config{}, append(keyProblems, duplicates...)
			}
		}

		return Config{}, append(keyProblems, decodeProblems(err)...)
	}

	if parseErr != nil {
		return Config{}, []Problem{{Severity: SeverityError, Message: parseErr.Error()}}
	}

	setIDs(cfg.Spaces, func(space *Space, id string) { space.ID = id })
	setIDs(cfg.Splits, func(split *Split, id string) { split.ID = id })
	setIDs(cfg.Grants, func(grant *Grant, id string) { grant.ID = id })

	return cfg, append(keyProblems, check(cfg, doc)...)
}

// setIDs fills each rule's ID from its key.
func setIDs[V any](rules map[string]V, set func(rule *V, id string)) {
	for id, rule := range rules {
		set(&rule, id)
		rules[id] = rule
	}
}

// checkKeyNames reports keys written in another case than their known name. The decoder
// matches keys without regard to case, but the editor finds them by their exact name.
func checkKeyNames(doc *document) []Problem {
	var problems []Problem
	for _, key := range doc.keys {
		for i := key.from; i < len(key.path); i++ {
			name, ok := knownName(key.path, i)
			if !ok || name == key.path[i] {
				continue
			}

			line, column := doc.start(key.ranges[i-key.from])
			problems = append(problems, Problem{
				Severity: SeverityError,
				Line:     line,
				Column:   column,
				Message:  fmt.Sprintf("write %q, not %q", name, key.path[i]),
			})
		}
	}

	return problems
}

// isDuplicate reports whether the decoder failed on a key or table header written a
// second time. go-toml has no error type for it, so the end of its message is matched:
// "key x is already defined" and "table x already exists". A table reopened after an
// inline table ("already exists as a value") is left to the decoder's message.
func isDuplicate(err error) bool {
	var decodeErr *toml.DecodeError
	if !errors.As(err, &decodeErr) {
		return false
	}

	message := decodeErr.Error()

	return strings.HasSuffix(message, "is already defined") || strings.HasSuffix(message, "already exists")
}

// coversDecodeError reports whether duplicates include one on the line where the decoder
// stopped, so they explain its error rather than hide a different one.
func coversDecodeError(duplicates []Problem, err error) bool {
	var decodeErr *toml.DecodeError
	if !errors.As(err, &decodeErr) {
		return false
	}

	line, _ := decodeErr.Position()

	return slices.ContainsFunc(duplicates, func(p Problem) bool { return p.Line == line })
}

// checkDuplicates reports each table header and each key written a second time, at the
// second one. The decoder stops at the first of them with a message in its own terms.
func checkDuplicates(doc *document) []Problem {
	var (
		problems    []Problem
		arrayTables [][]string
	)
	for _, t := range doc.tables {
		if t.arrayTable {
			arrayTables = append(arrayTables, t.path)
		}
	}

	report := func(r unstable.Range, message string) {
		line, column := doc.start(r)
		problems = append(problems, Problem{
			Severity: SeverityError,
			Line:     line,
			Column:   column,
			Message:  message,
		})
	}

	headers := map[string]bool{}
	keys := map[string]bool{}
	for _, key := range doc.keys {
		if slices.ContainsFunc(arrayTables, func(prefix []string) bool {
			return len(key.path) >= len(prefix) && slices.Equal(key.path[:len(prefix)], prefix)
		}) {
			continue
		}

		name := fmt.Sprintf("%q", key.path)
		if key.header {
			if headers[name] {
				report(key.ranges[len(key.ranges)-1], fmt.Sprintf("[%s] is defined twice", joinKey(key.path)))
			}
			headers[name] = true

			continue
		}

		if keys[name] {
			report(key.ranges[0], setTwiceMessage(key.path))
		}
		keys[name] = true
	}

	return problems
}

func setTwiceMessage(path []string) string {
	if section, ok := matchName(sectionNames(), path[0]); ok && len(path) >= 3 {
		return fmt.Sprintf("%s %q: %s is set twice", ruleNames[section], path[1], joinKey(path[2:]))
	}

	return fmt.Sprintf("%s is set twice", joinKey(path))
}

func joinKey(path []string) string {
	parts := make([]string, len(path))
	for i, part := range path {
		parts[i] = quoteKey(part)
	}

	return strings.Join(parts, ".")
}

// knownName returns the section or rule key that the part of path at index i names when
// case is ignored. A rule key is looked up in the section the path names in any case.
func knownName(path []string, i int) (string, bool) {
	switch i {
	case 0:
		return matchName(sectionNames(), path[0])
	case 2:
		section, ok := matchName(sectionNames(), path[0])
		if !ok {
			return "", false
		}

		return matchName(ruleKeys(section), path[2])
	default:
		return "", false
	}
}

// matchName returns the name in names that name matches when case is ignored.
func matchName(names []string, name string) (string, bool) {
	for _, n := range names {
		if strings.EqualFold(n, name) {
			return n, true
		}
	}

	return "", false
}

func sectionNames() []string {
	return slices.Sorted(maps.Keys(ruleNames))
}

func ruleKeys(section string) []string {
	values := ruleValues(section)

	keys := make([]string, len(values))
	for i, kv := range values {
		keys[i] = kv.Key
	}

	return keys
}

// typeMessage says what the value at key must be, in the file's terms, for a value of
// the wrong type.
func typeMessage(key []string) string {
	if len(key) == 1 && strings.EqualFold(key[0], "send_delay") {
		return "send_delay must be a whole number of seconds"
	}

	section, ok := matchName(sectionNames(), key[0])
	if !ok {
		return fmt.Sprintf("%s has a value of the wrong type", strings.Join(key, "."))
	}

	if len(key) == 1 {
		return fmt.Sprintf("%s must be a table", section)
	}

	rule := fmt.Sprintf("%s %q", ruleNames[section], key[1])
	if len(key) == 2 {
		return rule + " must be a table"
	}

	for _, kv := range ruleValues(section) {
		if strings.EqualFold(kv.Key, key[2]) {
			return fmt.Sprintf("%s: %s must be %s", rule, kv.Key, valueKind(kv.Value))
		}
	}

	return fmt.Sprintf("%s: %s has a value of the wrong type", rule, strings.Join(key[2:], "."))
}

func valueKind(value any) string {
	switch value.(type) {
	case bool:
		return "true or false"
	case int:
		return "a whole number"
	case []string:
		return "a list of strings"
	default:
		return "a string"
	}
}

func decodeProblems(err error) []Problem {
	var strictErr *toml.StrictMissingError
	if errors.As(err, &strictErr) {
		problems := make([]Problem, 0, len(strictErr.Errors))
		for _, e := range strictErr.Errors {
			line, column := e.Position()
			problems = append(problems, Problem{
				Severity: SeverityError,
				Line:     line,
				Column:   column,
				Message:  fmt.Sprintf("unknown key %s", strings.Join(e.Key(), ".")),
			})
		}

		return problems
	}

	var decodeErr *toml.DecodeError
	if errors.As(err, &decodeErr) {
		line, column := decodeErr.Position()

		// The decoder reports a value of the wrong type as "cannot decode ..." or "cannot
		// store ...", naming Go types; only those are put in the file's terms.
		message := strings.TrimPrefix(decodeErr.Error(), "toml: ")
		if key := decodeErr.Key(); len(key) > 0 && strings.HasPrefix(message, "cannot ") {
			message = typeMessage(key)
		}

		return []Problem{{
			Severity: SeverityError,
			Line:     line,
			Column:   column,
			Message:  message,
		}}
	}

	return []Problem{{Severity: SeverityError, Message: err.Error()}}
}

func check(cfg Config, doc *document) []Problem {
	var problems []Problem
	report := func(section, id, key, format string, args ...any) {
		line, column := doc.position(section, id, key)
		problems = append(problems, Problem{
			Severity: SeverityError,
			Line:     line,
			Column:   column,
			Message:  fmt.Sprintf(format, args...),
		})
	}

	if cfg.SendDelay != nil && (*cfg.SendDelay < 0 || *cfg.SendDelay > maxSendDelay) {
		line, column := doc.keyPosition("send_delay")
		problems = append(problems, Problem{
			Severity: SeverityError,
			Line:     line,
			Column:   column,
			Message:  fmt.Sprintf("send_delay must be between 0 and %d seconds", maxSendDelay),
		})
	}

	aliasOwner := map[string]string{}
	for _, id := range sortedKeys(cfg.Spaces) {
		space := cfg.Spaces[id]
		if !idPattern.MatchString(id) {
			report("spaces", id, "", "space %q: an ID is lowercase letters, digits, and dashes", id)
		}

		if !slices.Contains(Colors, space.Color) {
			report("spaces", id, "color", "space %q: color must be one of %s", id, strings.Join(Colors, ", "))
		}

		// A top-level Space may have no aliases: it holds Spaces, or it is waiting for
		// them or for an address. A Space inside another receives mail only through its
		// own aliases.
		inner := cfg.InnerSpaces(id)
		if len(space.Aliases) == 0 && space.Parent != "" {
			report("spaces", id, "aliases", "space %q: aliases must list at least one address", id)
		}

		if message := checkParent(cfg, id, inner); message != "" {
			report("spaces", id, "parent", "space %q: %s", id, message)
		}

		for _, alias := range space.Aliases {
			if message := checkAlias(alias); message != "" {
				report("spaces", id, "aliases", "space %q: %s", id, message)
				continue
			}

			key := strings.ToLower(alias)
			if owner, ok := aliasOwner[key]; ok {
				report("spaces", id, "aliases", "space %q: %s is already in space %q", id, alias, owner)
				continue
			}
			aliasOwner[key] = id
		}
	}

	for _, id := range sortedKeys(cfg.Splits) {
		if !idPattern.MatchString(id) {
			report("splits", id, "", "split %q: an ID is lowercase letters, digits, and dashes", id)
		}

		if len(cfg.Splits[id].From) == 0 {
			report("splits", id, "from", "split %q: from must list at least one sender", id)
		}
	}

	for _, id := range sortedKeys(cfg.Grants) {
		if !idPattern.MatchString(id) {
			report("grants", id, "", "grant %q: an ID is lowercase letters, digits, and dashes", id)
		}

		for _, spaceID := range cfg.Grants[id].Spaces {
			if _, ok := cfg.Spaces[spaceID]; !ok {
				report("grants", id, "spaces", "grant %q: there is no space %q", id, spaceID)
			}
		}
	}

	return problems
}

// checkParent returns what is wrong with where the Space with id sits, or an empty
// string when it is at the top level or inside a top-level Space. inner holds the IDs of
// the Spaces inside it.
func checkParent(cfg Config, id string, inner []string) string {
	parentID := cfg.Spaces[id].Parent
	if parentID == "" {
		return ""
	}

	parent, ok := cfg.Spaces[parentID]
	switch {
	case parentID == id:
		return "a space cannot be inside itself"
	case !ok:
		return fmt.Sprintf("there is no space %q to be inside", parentID)
	case len(inner) > 0:
		return fmt.Sprintf("it holds %s, so it cannot be inside another space", quoteList(inner))
	case parent.Parent != "":
		return fmt.Sprintf("space %q is inside another space; a space can be inside only a top-level space", parentID)
	default:
		return ""
	}
}

func quoteList(ids []string) string {
	quoted := make([]string, len(ids))
	for i, id := range ids {
		quoted[i] = fmt.Sprintf("%q", id)
	}

	return strings.Join(quoted, ", ")
}

var domainPattern = regexp.MustCompile(`(?i)^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// checkAlias returns what is wrong with a Space alias, or an empty string when it is an
// address or *@ followed by a domain.
func checkAlias(alias string) string {
	if rest, ok := strings.CutPrefix(alias, "*@"); ok {
		if !domainPattern.MatchString(rest) {
			return fmt.Sprintf("%q must be *@ followed by a domain, such as *@example.com", alias)
		}

		return ""
	}

	if strings.Contains(alias, "*") {
		return fmt.Sprintf("%q has a * that is not at the start of *@domain; write an address or *@domain", alias)
	}

	local, domain, ok := strings.Cut(alias, "@")
	if !ok || local == "" || domain == "" || strings.ContainsFunc(alias, unicode.IsSpace) {
		return fmt.Sprintf("%q is not an address", alias)
	}

	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	return keys
}
