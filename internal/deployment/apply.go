package deployment

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"dotloom/internal/manifest"
	"dotloom/internal/repository"

	"github.com/pelletier/go-toml/v2"
)

const packagesFileName = "dotfiles.toml"
const historyName = "commit_history.toml"

func Apply(dir string) (string, error) {
	return repository.WithRepository(dir, func(r repository.Repo, state string) (string, error) {
		if err := recoverTransaction(state); err != nil {
			return "", err
		}
		history, err := manifest.LoadHistory(string(r))
		if err != nil {
			return "", err
		}
		hash := repository.Pinned(history)
		if hash == "" {
			return "", errors.New("no commit pinned yet; run dotloom sync first")
		}
		if _, err := hex.DecodeString(hash); err != nil || (len(hash) != 40 && len(hash) != 64) {
			return "", fmt.Errorf("invalid pinned commit %q", hash)
		}
		resolved, err := r.Git("rev-parse", "--verify", hash+"^{commit}")
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(resolved) != hash {
			return "", fmt.Errorf("expected a full commit ID, got %q", hash)
		}
		return hash, deploy(r, state, hash, history)
	})
}

func key(target string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(target))) }

func deploy(r repository.Repo, state, hash string, history *manifest.History) error {
	dir := string(r)
	current := filepath.Join(state, "current")

	old := map[string]string{}
	active, err := os.Readlink(current)
	if err == nil {
		cfg, err := manifest.LoadPackages(current)
		if err != nil {
			return err
		}
		old, err = repository.Mappings(cfg, dir)
		if err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	data, err := r.Git("show", hash+":"+packagesFileName)
	if err != nil {
		return err
	}
	var cfg manifest.Config
	if err := toml.Unmarshal([]byte(data), &cfg); err != nil {
		return err
	}
	files, err := repository.Mappings(&cfg, dir)
	if err != nil {
		return err
	}
	targets := maps.Clone(old)
	maps.Copy(targets, files)
	var changes []change
	for _, target := range slices.Sorted(maps.Keys(targets)) {
		link := filepath.Join(current, key(target))
		info, err := os.Lstat(target)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if old[target] != "" {
			if dest, err := os.Readlink(target); err != nil || dest != link {
				return fmt.Errorf("managed link changed: %s", target)
			}
			if files[target] != "" {
				continue
			}
		} else if info != nil && !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace %s", target)
		}
		changes = append(changes, change{target, link, old[target] != "", info != nil})
	}
	if active != "" {
		// The active snapshot has its own history. The repository pin can be newer.
		deployed, err := manifest.LoadHistory(current)
		if err != nil {
			return err
		}
		if repository.Pinned(deployed) == hash {
			return nil
		}
	}
	next, err := os.MkdirTemp(state, hash+"-")
	if err != nil {
		return err
	}
	defer func() {
		active, err := os.Readlink(current)
		if (err == nil && active != next) || errors.Is(err, os.ErrNotExist) {
			os.RemoveAll(next)
		}
	}()
	if err := os.WriteFile(filepath.Join(next, packagesFileName), []byte(data), 0400); err != nil {
		return err
	}
	if err := manifest.SaveHistory(next, history); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Join(next, historyName), 0400); err != nil {
		return err
	}
	for _, name := range []string{packagesFileName, historyName} {
		if err := repository.Flush(filepath.Join(next, name)); err != nil {
			return err
		}
	}
	if err := materialize(r, state, next, hash, files); err != nil {
		return err
	}
	for target := range files {
		if old[target] != "" {
			backup := filepath.Join(current, key(target)+".original")
			if err := os.Link(backup, filepath.Join(next, key(target)+".original")); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return activate(dir, current, next, changes)
}

type change struct {
	target, link   string
	remove, exists bool
}

func copyOriginal(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, src); err != nil {
		return err
	}
	if err := out.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	return out.Sync()
}

// Retain originals independently of snapshot retention. The snapshot link
// keeps the original layout compatible with deployments made before caching.
func backupOriginal(state, next, target, saved string) error {
	dir := filepath.Join(state, "backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := key(target) + ".original"
	original := filepath.Join(next, name)
	if err := copyOriginal(saved, original); err != nil {
		return err
	}
	if err := os.Link(original, filepath.Join(dir, filepath.Base(next)+"-"+name)); err != nil {
		return err
	}
	return repository.Flush(dir)
}
