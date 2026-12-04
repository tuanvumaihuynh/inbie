package config

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Load decodes config.toml and checks it. It returns every problem at once. An empty
// document is an empty config.
func Load(data []byte) (Config, []Problem) {
	var cfg Config

	decoder := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, decodeProblems(err)
	}

	doc, err := parse(data)
	if err != nil {
		return Config{}, []Problem{{Severity: SeverityError, Message: err.Error()}}
	}

	return cfg, append(checkKeyNames(doc), check(cfg, doc)...)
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

// knownName returns the section or rule key that the part of path at index i names when
// case is ignored.
func knownName(path []string, i int) (string, bool) {
	var names []string
	switch i {
	case 0:
		names = slices.Sorted(maps.Keys(ruleNames))
	case 2:
		names = ruleKeys(path[0])
	}

	for _, name := range names {
		if strings.EqualFold(name, path[i]) {
			return name, true
		}
	}

	return "", false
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

		return []Problem{{
			Severity: SeverityError,
			Line:     line,
			Column:   column,
			Message:  strings.TrimPrefix(decodeErr.Error(), "toml: "),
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

	aliasOwner := map[string]string{}
	for _, id := range sortedKeys(cfg.Spaces) {
		space := cfg.Spaces[id]
		if !idPattern.MatchString(id) {
			report("spaces", id, "", "space %q: an ID is lowercase letters, digits, and dashes", id)
		}

		if !slices.Contains(Colors, space.Color) {
			report("spaces", id, "color", "space %q: color must be one of %s", id, strings.Join(Colors, ", "))
		}

		if len(space.Aliases) == 0 {
			report("spaces", id, "aliases", "space %q: aliases must list at least one address", id)
		}

		for _, alias := range space.Aliases {
			if !strings.Contains(alias, "@") {
				report("spaces", id, "aliases", "space %q: %q is not an address", id, alias)
				continue
			}

			if owner, ok := aliasOwner[alias]; ok {
				report("spaces", id, "aliases", "space %q: %s is already in space %q", id, alias, owner)
				continue
			}
			aliasOwner[alias] = id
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

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	return keys
}
