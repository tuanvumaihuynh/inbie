package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

func newSpacesCommand(root *rootOptions) *cobra.Command {
	var json bool
	cmd := &cobra.Command{
		Use:   "spaces",
		Short: "List Spaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			cfg, err := core.getConfig(cmd.Context())
			if err != nil {
				return err
			}

			return printRows(cmd.OutOrStdout(), json, "ID\tCOLOR\tSYMBOL\tALIASES", cfg.GetSpaces(), func(space *inbiev1.Space) string {
				return fmt.Sprintf("%s\t%s\t%s\t%s", space.GetId(), space.GetColor(), space.GetSymbol(), strings.Join(space.GetAliases(), ", "))
			})
		},
	}

	cmd.Flags().BoolVar(&json, "json", false, "print one JSON object per Space")
	cmd.AddCommand(newSpacesSetCommand(root), newSpacesRemoveCommand(root))

	return cmd
}

func newSpacesSetCommand(root *rootOptions) *cobra.Command {
	var color, symbol string
	var aliases []string
	cmd := &cobra.Command{
		Use:   "set <id>",
		Short: "Create or replace a Space",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			client := inbiev1connect.NewConfigServiceClient(core.client)
			_, err = client.PutSpace(cmd.Context(), &inbiev1.PutSpaceRequest{
				Space: &inbiev1.Space{Id: args[0], Color: color, Symbol: symbol, Aliases: aliases},
			})

			return core.commandError(err, "space", args[0])
		},
	}

	cmd.Flags().StringVar(&color, "color", "", "Space color")
	cmd.Flags().StringVar(&symbol, "symbol", "", "Space symbol")
	cmd.Flags().StringArrayVar(&aliases, "alias", nil, "email alias (repeat for each alias)")

	return cmd
}

func newSpacesRemoveCommand(root *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Remove a Space",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			client := inbiev1connect.NewConfigServiceClient(core.client)
			_, err = client.DeleteSpace(cmd.Context(), &inbiev1.DeleteSpaceRequest{Id: args[0]})

			return core.commandError(err, "space", args[0])
		},
	}
}
