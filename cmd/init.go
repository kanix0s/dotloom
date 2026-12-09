/*
Copyright © 2026 Matt Labrecque <ml@mlabrecque.dev>
*/
package cmd

import (
	"dotloom/internal/manifest"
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
	Short: "Initalize a new dotfiles repository",
	Long: `Initalize a new dotfiles repository, complete with git structure and
	manifest TOML files for management of deployments. Sets read-only status to 
	the commit history file.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("init called")

		// Get the dotfile location
		flagArg, err := cmd.Flags().GetString("location")
		if err != nil {
			log.Fatal(err)
		}

		// Get the home directory location
		homeDir, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}

		repoDir := filepath.Join(homeDir, flagArg)

		if flagArg != "." {
			if filepath.IsAbs(flagArg) {
				repoDir = flagArg
			} else {
				repoDir = filepath.Join(homeDir, flagArg)
			}
		}

		buildRepo(repoDir)
		createFiles(repoDir)

	},
}

func init() {
	rootCmd.AddCommand(initCmd)
	initCmd.Flags().StringP("location", "l", "dotfiles", "Change the default location of the dotfile repo")
}

func buildRepo(repoDir string) string {

	os.MkdirAll(repoDir, 0755)
	_, err := git.PlainInit(repoDir, false)
	if err != nil {
		log.Fatal(err)
	}
	return "Success"
}

func createFiles(repoDir string) string {

	pkgs := &manifest.Config{Package: map[string]manifest.Package{}}
	if err := manifest.SavePackages(repoDir, pkgs); err != nil {
		log.Fatal(err)
	}

	history := &manifest.History{Deployments: []manifest.Deployment{{Version: 1}}}
	if err := manifest.SaveHistory(repoDir, history); err != nil {
		log.Fatal(err)
	}

	return "Success"
}
