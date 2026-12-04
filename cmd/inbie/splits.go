package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

func newSplitsCommand(root *rootOptions) *cobra.Command {
	var json bool
	cmd := &cobra.Command{
		Use:   "splits",
		Short: "List splits",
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

			return printRows(cmd.OutOrStdout(), json, "ID\tFROM", cfg.GetSplits(), func(split *inbiev1.Split) string {
				return fmt.Sprintf("%s\t%s", split.GetId(), strings.Join(split.GetFrom(), ", "))
			})
		},
	}

	cmd.Flags().BoolVar(&json, "json", false, "print one JSON object per split")
	cmd.AddCommand(newSplitsSetCommand(root), newSplitsRemoveCommand(root))

	return cmd
}

func newSplitsSetCommand(root *rootOptions) *cobra.Command {
	var from []string
	cmd := &cobra.Command{
		Use:   "set <id>",
		Short: "Create or replace a split",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			client := inbiev1connect.NewConfigServiceClient(core.client)
			_, err = client.PutSplit(cmd.Context(), &inbiev1.PutSplitRequest{
				Split: &inbiev1.Split{Id: args[0], From: from},
			})

			return core.commandError(err, "split", args[0])
		},
	}

	cmd.Flags().StringArrayVar(&from, "from", nil, "sender pattern (repeat for each pattern)")
	if err := cmd.MarkFlagRequired("from"); err != nil {
		panic(err)
	}

	return cmd
}

func newSplitsRemoveCommand(root *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Remove a split",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			client := inbiev1connect.NewConfigServiceClient(core.client)
			_, err = client.DeleteSplit(cmd.Context(), &inbiev1.DeleteSplitRequest{Id: args[0]})

			return core.commandError(err, "split", args[0])
		},
	}
}
