package repository

import (
	"dotloom/internal/manifest"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/pelletier/go-toml/v2"
)

const packagesFileName = "dotfiles.toml"
const historyName = "commit_history.toml"

type Repo string

func (r Repo) Git(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-replace-objects", "--literal-pathspecs"}, args...)...)
	cmd.Dir = string(r)
	data, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("git %s: %w %s", args[0], err, exit.Stderr)
		}
	}
	return string(data), err
}

func Mappings(cfg *manifest.Config, dir string) (map[string]string, error) {
	out := map[string]string{}
	for _, pkg := range cfg.Package {
		for _, f := range pkg.Files {
			first, _, _ := strings.Cut(f.Source, "/")
			if _, err := filepath.Localize(f.Source); err != nil || f.Source == "." || slices.Contains([]string{".git", packagesFileName, historyName}, strings.ToLower(first)) {
				return nil, fmt.Errorf("invalid source %q", f.Source)
			}
			if !filepath.IsAbs(f.Target) || filepath.Clean(f.Target) != f.Target {
				return nil, fmt.Errorf("invalid target %q", f.Target)
			}
			inside, err := Inside(dir, f.Target)
			if err != nil || inside || out[f.Target] != "" {
				return nil, fmt.Errorf("invalid or duplicate target %q", f.Target)
			}
			out[f.Target] = f.Source
		}
	}
	return out, nil
}

func (r Repo) commit() (string, error) {
	dir := string(r)
	cfg, err := manifest.LoadPackages(dir)
	if err != nil {
		return "", err
	}
	files, err := Mappings(cfg, dir)
	if err != nil {
		return "", err
	}
	paths := map[string]bool{packagesFileName: true}
	for _, src := range files {
		paths[src] = true
	}
	existing := slices.Sorted(maps.Keys(paths))
	for _, src := range existing {
		p := filepath.Join(dir, src)
		actual, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", err
		}
		info, err := os.Lstat(p)
		if err != nil || actual != p || !info.Mode().IsRegular() {
			return "", fmt.Errorf("expected regular source %q", src)
		}
	}
	// Include deletions from the previous Git tree even after a failed deployment.
	if _, err := r.Git("rev-parse", "--verify", "HEAD"); err == nil {
		listing, err := r.Tree("HEAD")
		if err != nil {
			return "", err
		}
		if _, ok := listing[packagesFileName]; ok {
			data, err := r.Git("show", "HEAD:"+packagesFileName)
			if err != nil {
				return "", err
			}
			var prev manifest.Config
			if err := toml.Unmarshal([]byte(data), &prev); err != nil {
				return "", err
			}
			old, err := Mappings(&prev, dir)
			if err != nil {
				return "", err
			}
			for _, src := range old {
				if _, err := os.Lstat(filepath.Join(dir, src)); errors.Is(err, os.ErrNotExist) {
					if _, ok := listing[src]; ok {
						paths[src] = true
					}
				}
			}
		}
	}
	names := slices.Sorted(maps.Keys(paths))
	// Stage current files separately: remove may already have staged deletions.
	if _, err := r.Git(append([]string{"add", "-f", "--"}, existing...)...); err != nil {
		return "", err
	}
	changes, err := r.Git(append([]string{"status", "--porcelain", "--"}, names...)...)
	if err != nil {
		return "", err
	}
	if changes != "" {
		if _, err := r.Git(append([]string{"commit", "--only", "-m", "Sync managed configuration", "--"}, names...)...); err != nil {
			return "", err
		}
	}
	hash, err := r.Git("rev-parse", "HEAD")
	return strings.TrimSpace(hash), err
}

func WithRepository(dir string, run func(Repo, string) (string, error)) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	state := filepath.Join(dir, ".git", "dotloom")
	if err := os.Mkdir(state, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	lock, err := Lock(dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	return run(Repo(dir), state)
}

func Pinned(h *manifest.History) string {
	if len(h.Deployments) == 0 {
		return ""
	}
	return h.Deployments[len(h.Deployments)-1].Commit
}

func Sync(dir string) (string, error) {
	return WithRepository(dir, func(r Repo, _ string) (string, error) {
		dir := string(r)
		history, err := manifest.LoadHistory(dir)
		if err != nil {
			return "", err
		}
		hash, err := r.commit()
		if err != nil {
			return "", err
		}
		if Pinned(history) == hash {
			return hash, nil
		}
		if len(history.Deployments) == 1 && Pinned(history) == "" {
			history.Deployments = nil
		}
		history.Deployments = append(history.Deployments, manifest.Deployment{Version: 1, Commit: hash})
		return hash, savePin(dir, history)
	})
}

// Publish the new pin atomically, replacing any legacy history symlink
// without writing through it into the active snapshot.
func savePin(dir string, h *manifest.History) error {
	data, err := toml.Marshal(h)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".commit_history-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Chmod(0400); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, historyName)); err != nil {
		return err
	}
	return Flush(dir)
}

// Inside reports whether child is equal to or located under parent.
func Inside(parent, child string) (bool, error) {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false, fmt.Errorf("compare %s against %s: %w", child, parent, err)
	}
	// Anything escaping the parent starts with a ".." path element.
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}

// Lock the repository directory itself. The OS releases this lock on exit.
func Lock(dir string) (*os.File, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock repository: %w", err)
	}
	return f, nil
}
