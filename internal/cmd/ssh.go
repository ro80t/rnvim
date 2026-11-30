package cmd

import (
	"github.com/spf13/cobra"

	"github.com/ro80t/rnvim/internal/nvimsetup"
	"github.com/ro80t/rnvim/internal/transport"
)

func newSSHCmd() *cobra.Command {
	var pf provisionFlags
	var port, identity string
	cmd := &cobra.Command{
		Use:   "ssh <[user@]host> [-- nvim args...]",
		Short: "Connect nvim over ssh",
		Args:  ownArgs(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			own, nvimArgs := splitNvimArgs(cmd, args)
			t := &transport.SSHTransport{Host: own[0], Port: port, Identity: identity}
			res, err := nvimsetup.Ensure(t, pf.options())
			if err != nil {
				return err
			}
			return t.RunInteractive(res.Env, res.Command(nvimArgs...)...)
		},
	}
	pf.register(cmd)
	cmd.Flags().StringVarP(&port, "port", "p", "", "ssh port")
	cmd.Flags().StringVarP(&identity, "identity", "i", "", "ssh identity file")
	return cmd
}
