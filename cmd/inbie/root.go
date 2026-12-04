package main

import (
	"github.com/spf13/cobra"

	"github.com/tuanvumaihuynh/inbie/internal/build"
)

type rootOptions struct {
	socketPath string
}

func newRootCommand() *cobra.Command {
	var opts rootOptions

	cmd := &cobra.Command{
		Use:           "inbie",
		Short:         "Read and organize your mail from the command line",
		Version:       build.Get().Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	cmd.PersistentFlags().StringVar(&opts.socketPath, "socket", "", "path of the core's Unix socket (default ~/Library/Application Support/Inbie/inbie.sock)")

	cmd.AddCommand(
		newServerCommand(&opts),
		newStatusCommand(&opts),
		newConfigCommand(),
		newSpacesCommand(&opts),
		newSplitsCommand(&opts),
		newGrantsCommand(&opts),
		newEventsCommand(&opts),
	)

	return cmd
}
