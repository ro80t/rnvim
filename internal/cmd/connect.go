package cmd

import "github.com/spf13/cobra"

func newConnectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connect",
		Short: "Provision nvim on a target (if needed) and attach to it",
	}
	cmd.AddCommand(
		newDevcontainerCmd(),
		newContainerCmd("docker"),
		newContainerCmd("podman"),
		newSSHCmd(),
	)
	return cmd
}

// splitNvimArgs separates the subcommand's own args from those after "--",
// which are passed straight to the remote nvim.
func splitNvimArgs(cmd *cobra.Command, args []string) (own, nvimArgs []string) {
	if n := cmd.ArgsLenAtDash(); n >= 0 {
		return args[:n], args[n:]
	}
	return args, nil
}

func ownArgs(min, max int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		own, _ := splitNvimArgs(cmd, args)
		return cobra.RangeArgs(min, max)(cmd, own)
	}
}
