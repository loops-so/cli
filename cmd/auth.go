package cmd

import "github.com/spf13/cobra"

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage authentication",
	Long:  "Manage stored API keys. If LOOPS_API_KEY is not empty, API requests use it instead of a stored key.",
}

func init() {
	rootCmd.AddCommand(authCmd)
}
