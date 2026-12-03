// Package config stores the user's settings in a small JSON file in the
// user configuration folder (%AppData%\HLGraffiti on Windows).
package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"hlgraffiti/internal/spray"
)

// AppDir is the folder name used for settings and caches.
const AppDir = "HLGraffiti"

// Config is everything the app remembers between runs.
type Config struct {
	Language    string         `json:"language,omitempty"`
	CustomRoots []string       `json:"customRoots,omitempty"`
	Targets     []string       `json:"targets,omitempty"`
	ReadOnly    bool           `json:"readOnly"`
	Backup      bool           `json:"backup"`
	Options     *spray.Options `json:"options,omitempty"`

	path string
}

// Path returns the location of the settings file.
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, AppDir, "config.json")
}

// Load reads the settings; missing or broken files give the defaults.
func Load() *Config {
	return LoadFrom(Path())
}

// LoadFrom reads settings from a specific file.
func LoadFrom(path string) *Config {
	c := &Config{ReadOnly: true, Backup: true}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, c)
	}
	c.path = path
	return c
}

// Save writes the settings.
func (c *Config) Save() error {
	if c.path == "" {
		return nil
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}

// Clone returns a copy that is safe to read without locks.
func (c *Config) Clone() *Config {
	n := *c
	n.CustomRoots = append([]string(nil), c.CustomRoots...)
	n.Targets = append([]string(nil), c.Targets...)
	if c.Options != nil {
		o := *c.Options
		n.Options = &o
	}
	return &n
}
