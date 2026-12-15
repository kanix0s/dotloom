package cmd

import (
	"dotloom/internal/repository"
	"dotloom/internal/settings"

	"github.com/spf13/cobra"
)

var syncCmd = &cobra.Command{
	Use: "sync", Short: "Commit and pin managed configuration", Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		dir, err := settings.RepoDir("")
		if err != nil {
			return err
		}
		hash, err := syncRepo(dir)
		if err == nil {
			cmd.Println("Pinned", hash)
		}
		return err
	},
}

func init()                               { rootCmd.AddCommand(syncCmd) }
func syncRepo(dir string) (string, error) { return repository.Sync(dir) }
