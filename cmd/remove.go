/*
Copyright © 2026 NAME HERE <EMAIL ADDRESS>
*/
package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"dotloom/internal/manifest"
	"dotloom/internal/repository"
	"dotloom/internal/settings"

	"github.com/spf13/cobra"
)

var removeCmd = &cobra.Command{
	Use:   "remove <package> [<package> ...]",
	Short: "Remove packages from the dotfiles repository",
	Long: `Remove named packages from the manifest and delete their repository copies.
Stage the manifest and file deletions for review. System targets are untouched
until you run sync to pin the removal and apply to deploy it.`,
	Args: cobra.MinimumNArgs(1),
	RunE: runRemove,
}

func runRemove(cmd *cobra.Command, names []string) error {
	repoDir, err := settings.RepoDir("")
	if err != nil {
		return err
	}
	lock, err := repository.Lock(repoDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	repo := repository.Repo(repoDir)
	if _, err := repo.Git("rev-parse", "--show-toplevel"); err != nil {
		return err
	}
	root, err := os.OpenRoot(repoDir)
	if err != nil {
		return fmt.Errorf("open repository directory: %w", err)
	}
	defer root.Close()

	if info, err := root.Lstat(packagesFileName); err != nil {
		return fmt.Errorf("inspect package manifest: %w", err)
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("package manifest %q must be a regular file", packagesFileName)
	}
	cfg, err := manifest.LoadPackages(repoDir)
	if err != nil {
		return err
	}
	sources, err := removalSources(cfg, names)
	if err != nil {
		return err
	}
	status, err := repo.Git("status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=no")
	if err != nil {
		return err
	}
	states := map[string]string{}
	for _, line := range strings.Split(status, "\x00") {
		if len(line) > 3 {
			states[line[3:]] = line[:2]
		}
	}
	index, err := repo.Git("ls-files", "-z")
	if err != nil {
		return err
	}
	tracked := map[string]bool{}
	for _, entry := range strings.Split(index, "\x00") {
		tracked[entry] = true
	}
	var deleted []string
	for _, source := range sources {
		if err := checkRemovalSource(root, source, tracked[source], states[source]); err != nil {
			return err
		}
	}

	// Keep the manifest entries until the file deletions are staged so a failed
	// removal can be retried by package name.
	for _, source := range sources {
		localPath := filepath.FromSlash(source)
		if err := root.Remove(localPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %q: %w", source, err)
		}
		if tracked[source] {
			deleted = append(deleted, source)
		}
		if err := pruneEmptyParents(root, path.Dir(source)); err != nil {
			return err
		}
	}

	if len(deleted) > 0 {
		if _, err := repo.Git(append([]string{"add", "-u", "--"}, deleted...)...); err != nil {
			return err
		}
	}
	for _, name := range names {
		delete(cfg.Package, name)
	}
	if err := manifest.SavePackages(repoDir, cfg); err != nil {
		return err
	}
	if _, err := repo.Git("add", "--", packagesFileName); err != nil {
		return fmt.Errorf("manifest saved but staging failed; stage %s before committing: %w", packagesFileName, err)
	}
	cmd.Println("Package removal staged. Run dotloom sync to pin, then dotloom apply to deploy.")
	return nil
}

func removalSources(cfg *manifest.Config, names []string) ([]string, error) {
	selected := make(map[string]bool, len(names))
	for _, name := range names {
		if _, exists := cfg.Package[name]; !exists {
			return nil, fmt.Errorf("package %q is not in the manifest", name)
		}
		selected[name] = true
	}

	retained := make(map[string]bool)
	for name, pkg := range cfg.Package {
		if !selected[name] {
			for _, file := range pkg.Files {
				retained[path.Clean(file.Source)] = true
			}
		}
	}

	var sources []string
	seen := make(map[string]bool)
	for _, name := range names {
		for _, file := range cfg.Package[name].Files {
			source := file.Source
			if _, err := filepath.Localize(source); err != nil || source == "." {
				return nil, fmt.Errorf("package %q has invalid repository source %q", name, source)
			}
			first, _, _ := strings.Cut(source, "/")
			switch strings.ToLower(first) {
			case ".git", packagesFileName, "commit_history.toml":
				return nil, fmt.Errorf("package %q source %q points to repository metadata", name, source)
			}
			if !retained[source] && !seen[source] {
				seen[source] = true
				sources = append(sources, source)
			}
		}
	}
	slices.Sort(sources)
	return sources, nil
}

func checkRemovalSource(root *os.Root, source string, tracked bool, status string) error {
	for dir := path.Dir(source); dir != "."; dir = path.Dir(dir) {
		info, err := root.Lstat(filepath.FromSlash(dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect repository directory %q: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("repository source %q has a non-directory or symlink parent %q", source, dir)
		}
	}
	info, err := root.Lstat(filepath.FromSlash(source))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("inspect repository source %q: %w", source, err)
	}
	if info != nil {
		if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("repository source %q is not a regular file or symlink", source)
		}
		if !tracked {
			return fmt.Errorf("repository source %q exists but is not in the Git index", source)
		}
	}
	if status != "" {
		if status[1] != ' ' && status[1] != 'D' {
			return fmt.Errorf("repository source %q has unstaged changes", source)
		}
		switch status[0] {
		case ' ', 'A', 'D':
		default:
			return fmt.Errorf("repository source %q has staged changes", source)
		}
	}
	return nil
}

func pruneEmptyParents(root *os.Root, dir string) error {
	for ; dir != "."; dir = path.Dir(dir) {
		entries, err := fs.ReadDir(root.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read repository directory %q: %w", dir, err)
		}
		if len(entries) != 0 {
			break
		}
		if err := root.Remove(filepath.FromSlash(dir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove empty repository directory %q: %w", dir, err)
		}
	}
	return nil
}

func init() {
	rootCmd.AddCommand(removeCmd)
}
