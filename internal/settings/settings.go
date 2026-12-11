// Package settings persists dotloom's per-user settings outside of any
// repository. The settings live in a single TOML file under the XDG base
// directory specification: $XDG_CONFIG_HOME/dotloom/settings.toml, resolved
// by internal/environment (defaulting to ~/.config/dotloom/settings.toml).
//
// Storing settings here keeps the program self-contained: dotloom owns its
// own configuration subtree instead of touching unrelated application config,
// while remaining independent of any one dotfiles repository. Commands can
// resolve the repository location without knowing where it lives beforehand.
package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"dotloom/internal/environment"

	"github.com/pelletier/go-toml/v2"
)

const (
	// appName names dotloom's subtree under $XDG_CONFIG_HOME.
	appName = "dotloom"
	// fileName is the settings file within the app's config directory.
	fileName = "settings.toml"
	// envHome optionally overrides the resolved repository location. It sits
	// above the saved settings and below an explicit --location flag.
	envHome = "DOTLOOM_HOME"
	// defaultLocation is the repository location used when nothing is set.
	defaultLocation = "dotfiles"
)

// Settings holds dotloom's persisted user configuration.
type Settings struct {
	// Location is the dotfiles repository directory, written by `dotloom
	// init`. Relative values are interpreted against the user's home
	// directory when the location is later resolved.
	Location string `toml:"location"`
}

// Load reads the settings file. A missing file yields an empty Settings
// rather than an error, so callers can fall back to defaults.
func Load() (*Settings, error) {
	path, err := filePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &Settings{}, nil
		}
		return nil, fmt.Errorf("read settings: %w", err)
	}
	var s Settings
	if err := toml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse settings: %w", err)
	}
	return &s, nil
}

// Save writes the settings file, creating dotloom's config directory if
// needed.
func (s *Settings) Save() error {
	dir, err := ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := toml.Marshal(s)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName), data, 0o644); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}

// RepoDir resolves the absolute path of the dotfiles repository. Precedence,
// highest first:
//
//  1. locationFlag: an explicit --location value ("" means not provided).
//  2. $DOTLOOM_HOME.
//  3. The location saved in the settings file by `dotloom init`.
//  4. The built-in default, "dotfiles" under the home directory.
//
// Relative results are joined onto the user's home directory.
func RepoDir(locationFlag string) (string, error) {
	location := locationFlag
	if location == "" {
		location = os.Getenv(envHome)
	}
	if location == "" {
		s, err := Load()
		if err != nil {
			return "", err
		}
		location = s.Location
	}
	if location == "" {
		location = defaultLocation
	}
	if !filepath.IsAbs(location) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		location = filepath.Join(home, location)
	}
	return filepath.Clean(location), nil
}

// ConfigDir returns dotloom's configuration directory,
// $XDG_CONFIG_HOME/dotloom.
func ConfigDir() (string, error) {
	xdg, err := environment.ResolveXDG()
	if err != nil {
		return "", err
	}
	return filepath.Join(xdg.ConfigHome, appName), nil
}

// filePath returns the full path of the settings file.
func filePath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fileName), nil
}
