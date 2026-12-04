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

// Space groups the mail sent to its aliases. ID is the key of its table.
type Space struct {
	ID      string   `toml:"-"`
	Color   string   `toml:"color"`
	Symbol  string   `toml:"symbol"`
	Aliases []string `toml:"aliases"`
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
