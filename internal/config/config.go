package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Config is everything a user sets in config.toml.
type Config struct {
	Spaces map[string]Space `toml:"spaces"`
	Splits map[string]Split `toml:"splits"`
	Grants map[string]Grant `toml:"grants"`
}

// Space groups the mail sent to its aliases.
type Space struct {
	Color   string   `toml:"color"`
	Symbol  string   `toml:"symbol"`
	Aliases []string `toml:"aliases"`
}

// Split moves the mail from its senders out of the main inbox.
type Split struct {
	From []string `toml:"from"`
}

// Grant lets a CLI caller read the mail of its Spaces.
type Grant struct {
	Spaces []string `toml:"spaces"`
	OTP    bool     `toml:"otp"`
}

// ruleNames maps each section of config.toml to the name of one of its rules.
var ruleNames = map[string]string{
	"spaces": "space",
	"splits": "split",
	"grants": "grant",
}

// ruleKeys returns the keys a rule of the section can set.
func ruleKeys(section string) []string {
	var values []KeyValue
	switch section {
	case "spaces":
		values = Space{}.values()
	case "splits":
		values = Split{}.values()
	case "grants":
		values = Grant{}.values()
	}

	keys := make([]string, len(values))
	for i, kv := range values {
		keys[i] = kv.Key
	}

	return keys
}

func (s Space) values() []KeyValue {
	return []KeyValue{
		{Key: "color", Value: s.Color},
		{Key: "symbol", Value: s.Symbol},
		{Key: "aliases", Value: s.Aliases},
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
