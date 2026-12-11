/*
Copyright © 2026 Matt Labrecque <[EMAIL]>
*/
package cmd

import (
	"dotloom/internal/manifest"
	"dotloom/internal/settings"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/spf13/cobra"
)

// packagesFileName mirrors the manifest package's layout constant; it is the
// manifest file add must stage alongside the package payload.
const packagesFileName = "dotfiles.toml"

// addCmd represents the add command
var addCmd = &cobra.Command{
	Use:   "add <config-path> <package-name>",
	Short: "Add a package to the target manifest",
	Long: `Accepts a configuration file or directory and adds it to the dotfiles
repository as a named package. The file(s) are copied into the repository
under the package name and recorded in the package manifest, each mapping its
repository source path to its system target path. The originals are left
untouched; creating the actual links on the system is the job of the
sync/apply command. Note it does not commit as the user must make a commit,
but this will link the configuration to the manifest.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Confirm the first arg is an absolute path to the config being added.
		configPath := args[0]
		if !filepath.IsAbs(configPath) {
			return fmt.Errorf("config path must be absolute: %s", configPath)
		}

		// The second arg is how it should be saved in the repo (name of folder).
		configName := args[1]

		// Resolve the repository location (settings file, $DOTLOOM_HOME,
		// or the default) so the dotfile can be pulled into the repo.
		dotfileRepo, err := settings.RepoDir("")
		if err != nil {
			return err
		}

		// Open the repository up front: failing here leaves the system
		// untouched, whereas discovering this after moving files would not.
		repo, err := git.PlainOpen(dotfileRepo)
		if err != nil {
			return fmt.Errorf("open dotfiles repository at %s (run 'dotloom init' first): %w", dotfileRepo, err)
		}
		worktree, err := repo.Worktree()
		if err != nil {
			return fmt.Errorf("open worktree: %w", err)
		}

		// Load the manifest and refuse to clobber an existing package.
		cfg, err := manifest.LoadPackages(dotfileRepo)
		if err != nil {
			return err
		}
		if _, exists := cfg.Package[configName]; exists {
			return fmt.Errorf("package %q already exists in the manifest", configName)
		}

		// Refuse configs already living inside the repo: their source would
		// point at themselves.
		if inside, err := pathInside(dotfileRepo, configPath); err != nil {
			return err
		} else if inside {
			return fmt.Errorf("config path is already inside the dotfiles repository: %s", configPath)
		}

		// The package payload lands in its own directory in the repo.
		destDir := filepath.Join(dotfileRepo, configName)
		if _, err := os.Stat(destDir); err == nil {
			return fmt.Errorf("%s already exists in the repository", destDir)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect %s: %w", destDir, err)
		}

		info, err := os.Stat(configPath)
		if err != nil {
			return fmt.Errorf("inspect config path: %w", err)
		}

		// Copy the config into the repo, splitting single files from whole
		// directories, and record every copied file in the package.
		pkg := manifest.Package{}
		added, err := importConfig(configPath, destDir, dotfileRepo, configName, info, &pkg)
		if err != nil {
			return err
		}
		if added == 0 {
			return fmt.Errorf("no files found to add under %s", configPath)
		}

		cfg.Package[configName] = pkg
		if err := manifest.SavePackages(dotfileRepo, cfg); err != nil {
			return err
		}

		// Stage the package payload and the updated manifest together so a
		// single commit records the addition atomically.
		for _, path := range []string{configName, packagesFileName} {
			if _, err := worktree.Add(path); err != nil {
				return fmt.Errorf("stage %s: %w", path, err)
			}
		}

		fmt.Printf("Added %d file(s) as package %q. Commit when ready.\n", added, configName)
		return nil
	},
}

// importConfig copies configPath into destDir, leaving the original in place,
// and appends one manifest File entry per copied file to pkg. Source is the
// repo-relative path (slash separated) of the copy; Target is its absolute
// system path, which the sync/apply command uses when it creates links.
func importConfig(configPath, destDir, dotfileRepo, configName string, info fs.FileInfo, pkg *manifest.Package) (int, error) {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return 0, fmt.Errorf("create %s: %w", destDir, err)
	}

	if !info.IsDir() {
		base := filepath.Base(configPath)
		dest := filepath.Join(destDir, base)
		if err := copyFile(configPath, dest); err != nil {
			return 0, err
		}
		pkg.Files = append(pkg.Files, manifest.File{
			Source: filepath.ToSlash(filepath.Join(configName, base)),
			Target: configPath,
		})
		return 1, nil
	}

	// Directory: walk it preserving the internal structure, moving each
	// regular file and recording it separately.
	added := 0
	err := filepath.WalkDir(configPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			log.Printf("skipping non-regular file: %s", path)
			return nil
		}
		rel, err := filepath.Rel(configPath, path)
		if err != nil {
			return fmt.Errorf("resolve relative path for %s: %w", path, err)
		}
		dest := filepath.Join(destDir, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fmt.Errorf("create %s: %w", filepath.Dir(dest), err)
		}
		if err := copyFile(path, dest); err != nil {
			return err
		}
		pkg.Files = append(pkg.Files, manifest.File{
			Source: filepath.ToSlash(filepath.Join(configName, rel)),
			Target: path,
		})
		added++
		return nil
	})
	if err != nil {
		return 0, err
	}
	return added, nil
}

// copyFile copies the contents and permission bits of src to dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy %s to %s: %w", src, dst, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close %s: %w", dst, err)
	}

	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("stat %s: %w", src, err)
	}
	if err := os.Chmod(dst, info.Mode()); err != nil {
		return fmt.Errorf("preserve permissions on %s: %w", dst, err)
	}
	return nil
}

// pathInside reports whether child is equal to or located under parent.
func pathInside(parent, child string) (bool, error) {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false, fmt.Errorf("compare %s against %s: %w", child, parent, err)
	}
	// Anything escaping the parent starts with a ".." path element.
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}

func init() {
	rootCmd.AddCommand(addCmd)
}
