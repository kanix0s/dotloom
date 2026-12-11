/*
Copyright © 2026 Matt Labrecque <ml@mlabrecque.dev>
*/
package cmd

import (
	"dotloom/internal/settings"
	"fmt"
	"log"
	"path/filepath"
    "github.com/go-git/go-git/v5"
	"github.com/spf13/cobra"
)

// addCmd represents the add command
var addCmd = &cobra.Command{
	Use:   "add",
	Short: "Add a package to the target manifest",
	Long: `Accepts and argument and automatically adds it the target manifest.
	Note it does not commit it as the user must make a commit, but this will link
	the configuration to the file.`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("add called")

		// confirm the first arg is an absolute path
		configPath := args[0]
		if !filepath.IsAbs(configPath) {
			log.Fatal("Path must be absolute")
		}

		// The third arg is how it should be saved in the repo (name of folder)
		configName := args[1]

		// Resolve the repository location (settings file, $DOTLOOM_HOME,
		// or the default) so the dotfile can be pulled into the repo.
		dotfileRepo, err := settings.RepoDir("")
		if err != nil {
			log.Fatal(err)
		}

		// Resolve the name and then add it to the target manifest toml file
		filepath.Join(dotfileRepo, configName) // This creates the directory in the dotfile repo

		// TODO: How can we handle both files and entire directories? The logic
		// should be split here
		// use os.Rename() with configName

		// Finally, add the file to git so it is tracked
		repo, err := git.PlainOpen(dotfileRepo)
		if err != nil {
			log.Fatal(err)
		}

		worktree, err := repo.Worktree()
		if err != nil {
			log.Fatal(err)
		}

		_, err = worktree.Add(configName)
		if err != nil {
			log.Fatal(err)
		}

	},
}

func init() {
	rootCmd.AddCommand(addCmd)
}
