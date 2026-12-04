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
