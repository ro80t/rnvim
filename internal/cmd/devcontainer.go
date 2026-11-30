package cmd

import (
	"github.com/spf13/cobra"

	"github.com/ro80t/rnvim/internal/devcontainer"
)

func newDevcontainerCmd() *cobra.Command {
	var feature string
	var pf provisionFlags
	cmd := &cobra.Command{
		Use:   "devcontainer [workspace]",
		Short: "Bring up a devcontainer and connect nvim",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			workspace := "."
			if len(args) > 0 {
				workspace = args[0]
			}
			return devcontainer.Connect(workspace, feature, pf.options())
		},
	}
	cmd.Flags().StringVar(&feature, "feature", "", "extra devcontainer feature ref to add via --additional-features (devcontainer.json is not modified)")
	pf.register(cmd)
	return cmd
}
