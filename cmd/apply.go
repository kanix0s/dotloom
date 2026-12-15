package cmd

import (
	"dotloom/internal/deployment"
	"dotloom/internal/settings"

	"github.com/spf13/cobra"
)

var applyCmd = &cobra.Command{
	Use: "apply", Short: "Deploy the commit pinned by dotloom sync", Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		dir, err := settings.RepoDir("")
		if err != nil {
			return err
		}
		hash, err := applyRepo(dir)
		if err == nil {
			cmd.Println("Deployed", hash)
		}
		return err
	},
}

func init()                                { rootCmd.AddCommand(applyCmd) }
func applyRepo(dir string) (string, error) { return deployment.Apply(dir) }
