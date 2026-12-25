package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Calendar struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	// Server is the server the user signed in to, which the stored password
	// belongs to. Calendars connected before 0.7.2 do not have it.
	Server     string `json:"server,omitempty"`
	Name       string `json:"name,omitempty"`
	Auth       string `json:"auth,omitempty"`
	Provider   string `json:"provider,omitempty"`
	Account    string `json:"account,omitempty"`
	CalendarID string `json:"calendarId,omitempty"`
	ReadOnly   bool   `json:"readOnly,omitempty"`
}

type GoogleAccount struct {
	ClientID string `json:"clientId"`
}

type Config struct {
	Timezone       string                   `json:"timezone"`
	Calendars      []Calendar               `json:"calendars"`
	GoogleAccounts map[string]GoogleAccount `json:"googleAccounts,omitempty"`
}

func Dir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "dankcalendar")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "dankcalendar")
}

func Path() string {
	return filepath.Join(Dir(), "config.json")
}

func Load() (*Config, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return &cfg, nil
}

// Save replaces the config file. If it fails, the old file is still intact.
func Save(cfg *Config) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return err
	}

	// A config that is a link stays one: write the file it points to.
	target := Path()
	if _, err := os.Lstat(target); err == nil {
		if target, err = filepath.EvalSymlinks(target); err != nil {
			return err
		}
	}
	// Renaming would replace a write-protected file.
	current, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err == nil {
		current.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	temp, err := os.CreateTemp(filepath.Dir(target), ".config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), target)
}
