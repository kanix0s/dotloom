/*
Copyright © 2026 Matt Labrecque <ml@mlabrecque.dev>
*/
package cmd

import (
	"dotloom/internal/manifest"
	"dotloom/internal/settings"
	"errors"
	"fmt"
	"github.com/go-git/go-git/v5"
	"github.com/spf13/cobra"
	"log"
	"os"
	"path/filepath"
)

// initCmd represents the init command
var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize a new dotfiles repository",
	Long: `Initialize a new dotfiles repository, complete with git structure and
	manifest TOML files for management of deployments. Sets read-only status to
	the commit history file.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Resolve the repository location: --location flag, $DOTLOOM_HOME,
		// saved settings, then the default.
		flagArg, err := cmd.Flags().GetString("location")
		if err != nil {
			return err
		}

		repoDir, err := settings.RepoDir(flagArg)
		if err != nil {
			return err
		}

		if err := buildRepo(repoDir); err != nil {
			return err
		}

		if err := createFiles(repoDir); err != nil {
			return err
		}

		// Persist the location so later commands can find the repo without
		// repeating --location.
		s := &settings.Settings{Location: repoDir}
		if err := s.Save(); err != nil {
			return err
		}

		cfgDir, err := settings.ConfigDir()
		if err != nil {
			return err
		}
		fmt.Printf("Initialized dotfiles repository at %s\n", repoDir)
		fmt.Printf("Saved location to %s\n", filepath.Join(cfgDir, "settings.toml"))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
	initCmd.Flags().StringP("location", "l", "", "Location of the dotfiles repo (default: ~/dotfiles)")
}

func buildRepo(repoDir string) error {
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		return fmt.Errorf("could not create repo directory: %w", err)
	}
	if _, err := git.PlainInit(repoDir, false); err != nil {
		if errors.Is(err, git.ErrRepositoryAlreadyExists) {
			log.Printf("Repository already exists at %s", repoDir)
		} else {
			return fmt.Errorf("could not initialize repository: %w", err)
		}
	}
	return nil
}

func createFiles(repoDir string) error {
	pkgs := &manifest.Config{Package: map[string]manifest.Package{}}
	if err := manifest.SavePackages(repoDir, pkgs); err != nil {
		return fmt.Errorf("could not write package manifest: %w", err)
	}

	history := &manifest.History{Deployments: []manifest.Deployment{{Version: 1}}}
	if err := manifest.SaveHistory(repoDir, history); err != nil {
		return fmt.Errorf("could not write commit history: %w", err)
	}

	return nil
}
