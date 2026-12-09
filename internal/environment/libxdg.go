// Package environment resolves the XDG base directories used by dotloom.
//
// dotloom follows the XDG Base Directory Specification on every supported
// platform. On macOS this is a deliberate choice: the same Linux-style XDG
// locations ($HOME/.config, $HOME/.cache, $HOME/.local/share,
// $HOME/.local/state) are resolved instead of Apple's native ~/Library
// conventions, so a dotfile layout behaves identically on Linux and macOS.
// No platform-specific code is required to achieve this consistency.
//
// The resolver is read-only. It inspects the process environment and the home
// directory, but never creates directories or mutates the environment.
package environment

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrRelativePath is returned when an XDG base directory variable is set to a
// path that is not absolute. The XDG specification requires these paths to be
// absolute, so a relative value is rejected rather than silently ignored.
var ErrRelativePath = errors.New("XDG path must be absolute")

// XDG holds the resolved XDG base directories.
type XDG struct {
	// ConfigHome is the base directory for user-specific configuration files.
	// Sourced from $XDG_CONFIG_HOME, defaulting to $HOME/.config.
	ConfigHome string

	// CacheHome is the base directory for user-specific non-essential data.
	// Sourced from $XDG_CACHE_HOME, defaulting to $HOME/.cache.
	CacheHome string

	// DataHome is the base directory for user-specific data files.
	// Sourced from $XDG_DATA_HOME, defaulting to $HOME/.local/share.
	DataHome string

	// StateHome is the base directory for user-specific state files.
	// Sourced from $XDG_STATE_HOME, defaulting to $HOME/.local/state.
	StateHome string
}

// Environment variable names and their Linux-style default subdirectories.
const (
	envConfigHome = "XDG_CONFIG_HOME"
	envCacheHome  = "XDG_CACHE_HOME"
	envDataHome   = "XDG_DATA_HOME"
	envStateHome  = "XDG_STATE_HOME"

	dirConfig = ".config"
	dirCache  = ".cache"
	dirData   = ".local/share"
	dirState  = ".local/state"
)

// lookupEnv reads an environment variable and reports whether it is set. It
// matches the signature of os.LookupEnv so the resolver can be driven by any
// environment source.
type lookupEnv func(key string) (string, bool)

// ResolveXDG resolves the XDG base directories from the process environment.
//
// It returns an error if any XDG variable is set to a relative path, or if a
// default directory is required but the home directory cannot be determined.
// ResolveXDG never modifies the filesystem or the environment.
func ResolveXDG() (XDG, error) {
	return resolveXDG(os.LookupEnv, os.UserHomeDir)
}

// resolveXDG is the testable core of ResolveXDG. lookup supplies environment
// variables and homeDir supplies the user's home directory. homeDir is
// consulted lazily, only when a default directory is needed, so a missing
// $HOME is tolerated as long as every XDG variable is set to an absolute path.
func resolveXDG(lookup lookupEnv, homeDir func() (string, error)) (XDG, error) {
	var (
		home     string
		homeErr  error
		homeDone bool
	)
	loadHome := func() (string, error) {
		if !homeDone {
			home, homeErr = homeDir()
			homeDone = true
		}
		return home, homeErr
	}

	configHome, err := resolveDir(lookup, envConfigHome, dirConfig, loadHome)
	if err != nil {
		return XDG{}, err
	}
	cacheHome, err := resolveDir(lookup, envCacheHome, dirCache, loadHome)
	if err != nil {
		return XDG{}, err
	}
	dataHome, err := resolveDir(lookup, envDataHome, dirData, loadHome)
	if err != nil {
		return XDG{}, err
	}
	stateHome, err := resolveDir(lookup, envStateHome, dirState, loadHome)
	if err != nil {
		return XDG{}, err
	}

	return XDG{
		ConfigHome: configHome,
		CacheHome:  cacheHome,
		DataHome:   dataHome,
		StateHome:  stateHome,
	}, nil
}

// resolveDir resolves a single XDG base directory named name.
//
// If name is set to a non-empty value it must be an absolute path; the value
// is cleaned and returned as-is. Otherwise the default subdirectory def is
// joined onto the home directory.
func resolveDir(lookup lookupEnv, name, def string, loadHome func() (string, error)) (string, error) {
	if v, ok := lookup(name); ok && v != "" {
		if !filepath.IsAbs(v) {
			return "", fmt.Errorf("environment: %s: %w (got %q)", name, ErrRelativePath, v)
		}
		return filepath.Clean(v), nil
	}
	home, err := loadHome()
	if err != nil {
		return "", fmt.Errorf("environment: cannot resolve default for %s: %w", name, err)
	}
	return filepath.Join(home, def), nil
}
