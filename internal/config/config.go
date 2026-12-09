package config

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// Config is everything a user sets in config.toml.
type Config struct {
	// SendDelay is how many seconds a sent message waits in the outbox, so Undo Send can
	// take it back; nil for the default.
	SendDelay *int             `toml:"send_delay"`
	Spaces    map[string]Space `toml:"spaces"`
	Splits    map[string]Split `toml:"splits"`
	Grants    map[string]Grant `toml:"grants"`
}

// The send delays config.toml allows, and the default.
const (
	DefaultSendDelay = 10 * time.Second
	maxSendDelay     = 60
)

// SendDelayOrDefault returns how long a sent message waits in the outbox.
func (c Config) SendDelayOrDefault() time.Duration {
	if c.SendDelay == nil {
		return DefaultSendDelay
	}

	return time.Duration(*c.SendDelay) * time.Second
}

// Space groups the mail sent to its aliases. ID is the key of its table. A Space with
// a Parent is inside that Space, which then also shows its mail; Spaces nest one level
// deep.
type Space struct {
	ID      string   `toml:"-"`
	Color   string   `toml:"color"`
	Symbol  string   `toml:"symbol"`
	Aliases []string `toml:"aliases"`
	Parent  string   `toml:"parent"`
}

// InnerSpaces returns the IDs of the Spaces inside the Space with id, sorted.
func (c Config) InnerSpaces(id string) []string {
	var ids []string
	for _, innerID := range slices.Sorted(maps.Keys(c.Spaces)) {
		if c.Spaces[innerID].Parent == id {
			ids = append(ids, innerID)
		}
	}

	return ids
}

// SpaceOf returns the ID of the Space that holds mail received at address: the Space
// with the address as an alias, else the one with a *@domain alias for its domain. It
// returns false when no Space covers the address. Case does not matter.
func (c Config) SpaceOf(address string) (string, bool) {
	address = strings.ToLower(strings.TrimSpace(address))
	ids := slices.Sorted(maps.Keys(c.Spaces))
	for _, id := range ids {
		if slices.ContainsFunc(c.Spaces[id].Aliases, func(alias string) bool {
			_, isPattern := patternDomain(alias)

			return !isPattern && strings.EqualFold(alias, address)
		}) {
			return id, true
		}
	}

	at := strings.LastIndexByte(address, '@')
	if at < 0 {
		return "", false
	}

	for _, id := range ids {
		if slices.ContainsFunc(c.Spaces[id].Aliases, func(alias string) bool {
			d, isPattern := patternDomain(alias)

			return isPattern && d == address[at+1:]
		}) {
			return id, true
		}
	}

	return "", false
}

// SpaceFilter returns what selects the mail of the Space with id: its addresses, and its
// *@domain domains without the addresses another Space names, joined with the mail of
// each Space inside it. It returns false when there is no such Space.
func (c Config) SpaceFilter(id string) (domain.DeliveredToFilter, bool) {
	if _, ok := c.Spaces[id]; !ok {
		return domain.DeliveredToFilter{}, false
	}

	filter := c.ownFilter(id)
	for _, innerID := range c.InnerSpaces(id) {
		filter = filter.Union(c.ownFilter(innerID))
	}

	return filter, true
}

// ownFilter returns what selects the mail the aliases of the Space with id cover.
func (c Config) ownFilter(id string) domain.DeliveredToFilter {
	space := c.Spaces[id]

	var filter domain.DeliveredToFilter
	for _, alias := range space.Aliases {
		if d, isPattern := patternDomain(alias); isPattern {
			filter.Domains = append(filter.Domains, d)
		} else {
			filter.Addresses = append(filter.Addresses, strings.ToLower(alias))
		}
	}

	for _, otherID := range slices.Sorted(maps.Keys(c.Spaces)) {
		if otherID == id {
			continue
		}

		for _, alias := range c.Spaces[otherID].Aliases {
			address := strings.ToLower(alias)
			at := strings.LastIndexByte(address, '@')
			if _, isPattern := patternDomain(alias); isPattern || at < 0 || !slices.Contains(filter.Domains, address[at+1:]) {
				continue
			}

			filter.Except = append(filter.Except, address)
		}
	}

	return filter
}

// patternDomain returns the lowercased domain of a *@domain alias, and false for an
// address.
func patternDomain(alias string) (string, bool) {
	d, ok := strings.CutPrefix(alias, "*@")

	return strings.ToLower(d), ok
}

// Split moves the mail from its senders out of the main inbox. ID is the key of its
// table.
type Split struct {
	ID   string   `toml:"-"`
	From []string `toml:"from"`
}

// Grant lets a CLI caller read the mail of its Spaces. ID is the key of its table.
type Grant struct {
	ID     string   `toml:"-"`
	Spaces []string `toml:"spaces"`
	OTP    bool     `toml:"otp"`
}

// ruleNames maps each section of config.toml to the name of one of its rules.
var ruleNames = map[string]string{
	"spaces": "space",
	"splits": "split",
	"grants": "grant",
}

// ruleValues returns the keys a rule of the section can set, with zero values.
func ruleValues(section string) []KeyValue {
	switch section {
	case "spaces":
		return Space{}.values()
	case "splits":
		return Split{}.values()
	case "grants":
		return Grant{}.values()
	default:
		return nil
	}
}

func (s Space) values() []KeyValue {
	return []KeyValue{
		{Key: "color", Value: s.Color},
		{Key: "symbol", Value: s.Symbol},
		{Key: "aliases", Value: s.Aliases},
		{Key: "parent", Value: s.Parent},
	}
}

func (s Split) values() []KeyValue {
	return []KeyValue{
		{Key: "from", Value: s.From},
	}
}

func (g Grant) values() []KeyValue {
	return []KeyValue{
		{Key: "spaces", Value: g.Spaces},
		{Key: "otp", Value: g.OTP},
	}
}

// Colors are the Space colors the app can show.
var Colors = []string{"blue", "purple", "pink", "red", "orange", "yellow", "green", "teal", "indigo", "gray"}

// DefaultPath returns ~/.config/inbie/config.toml.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("user home dir: %w", err)
	}

	return filepath.Join(home, ".config", "inbie", "config.toml"), nil
}
