// Package manifest reads and writes the TOML manifests at a dotloom
// repository root: dotfiles.toml (the package manifest) and
// commit_history.toml (the append-only deployment history).
//
// Packages are keyed by name under [package.<name>]; each package holds any
// number of [[package.<name>.file]] entries mapping a repo source path to a
// system target path. History appends one [[deployment]] entry per deployment.
package manifest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

const (
	packagesFileName = "dotfiles.toml"
	historyFileName  = "commit_history.toml"
)

// File maps one source path in the repository to a target path on the system.
type File struct {
	Source string `toml:"source"`
	Target string `toml:"target"`
}

// Package holds every config file belonging to one named package. It
// marshals as [package.<name>] with [[package.<name>.file]] entries.
type Package struct {
	Files []File `toml:"file"`
}

// Config is the package manifest stored in dotfiles.toml.
type Config struct {
	Package map[string]Package `toml:"package"`
}

// Deployment records one deployment: the schema version it ran under and the
// repository commit it deployed.
type Deployment struct {
	Version int    `toml:"version"`
	Commit  string `toml:"commit"`
}

// History is the append-only deployment log stored in commit_history.toml.
type History struct {
	Deployments []Deployment `toml:"deployment"`
}

// LoadPackages reads and decodes the package manifest in repoDir.
func LoadPackages(repoDir string) (*Config, error) {
	data, err := os.ReadFile(filepath.Join(repoDir, packagesFileName))
	if err != nil {
		return nil, fmt.Errorf("read package manifest: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse package manifest: %w", err)
	}
	// An empty [package] section decodes to nil; hand back an assignable map.
	if cfg.Package == nil {
		cfg.Package = map[string]Package{}
	}
	return &cfg, nil
}

// SavePackages encodes cfg and writes it as the package manifest in repoDir.
func SavePackages(repoDir string, cfg *Config) error {
	data, err := toml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode package manifest: %w", err)
	}
	return replacePackageManifest(filepath.Join(repoDir, packagesFileName), data)
}

func replacePackageManifest(path string, data []byte) error {
	mode := fs.FileMode(0o644)
	info, err := os.Lstat(path)
	if err == nil {
		// Preserve the existing write behavior for callers using a symlink.
		if info.Mode()&os.ModeSymlink != 0 {
			return writeManifest(path, data)
		}
		mode = info.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("inspect %s: %w", path, err)
	}

	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("create temporary manifest for %s: %w", path, err)
	}
	defer os.Remove(temp.Name())
	defer temp.Close()

	if _, err := temp.Write(data); err != nil {
		return fmt.Errorf("write temporary manifest for %s: %w", path, err)
	}
	if err := temp.Chmod(mode); err != nil {
		return fmt.Errorf("set manifest permissions for %s: %w", path, err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary manifest for %s: %w", path, err)
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// LoadHistory reads and decodes the deployment history in repoDir.
func LoadHistory(repoDir string) (*History, error) {
	data, err := os.ReadFile(filepath.Join(repoDir, historyFileName))
	if err != nil {
		return nil, fmt.Errorf("read deployment history: %w", err)
	}
	var h History
	if err := toml.Unmarshal(data, &h); err != nil {
		return nil, fmt.Errorf("parse deployment history: %w", err)
	}
	return &h, nil
}

// SaveHistory encodes h and writes it as the deployment history in repoDir.
func SaveHistory(repoDir string, h *History) error {
	data, err := toml.Marshal(h)
	if err != nil {
		return fmt.Errorf("encode deployment history: %w", err)
	}
	return writeManifest(filepath.Join(repoDir, historyFileName), data)
}

func writeManifest(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
