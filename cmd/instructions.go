package cmd

import (
	_ "embed"
	"fmt"

	"github.com/spf13/cobra"
)

//go:embed instructions.txt
var instructions string

var instructionsCmd = &cobra.Command{
	Use:   "instructions",
	Short: "Print how to set up the CLI and send a first email",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		_, err := fmt.Fprint(cmd.OutOrStdout(), instructions)
		return err
	},
}

func init() {
	rootCmd.AddCommand(instructionsCmd)
}
