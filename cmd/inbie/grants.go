package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

func newGrantsCommand(root *rootOptions) *cobra.Command {
	var json bool
	cmd := &cobra.Command{
		Use:   "grants",
		Short: "List grants",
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

			return printRows(cmd.OutOrStdout(), json, "ID\tSPACES\tOTP", cfg.GetGrants(), func(grant *inbiev1.Grant) string {
				return fmt.Sprintf("%s\t%s\t%t", grant.GetId(), strings.Join(grant.GetSpaces(), ", "), grant.GetOtp())
			})
		},
	}

	cmd.Flags().BoolVar(&json, "json", false, "print one JSON object per grant")
	cmd.AddCommand(newGrantsSetCommand(root), newGrantsRemoveCommand(root))

	return cmd
}

func newGrantsSetCommand(root *rootOptions) *cobra.Command {
	var spaces []string
	var otp bool
	cmd := &cobra.Command{
		Use:   "set <id>",
		Short: "Create or replace a grant",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			client := inbiev1connect.NewConfigServiceClient(core.client)
			_, err = client.PutGrant(cmd.Context(), &inbiev1.PutGrantRequest{
				Grant: &inbiev1.Grant{Id: args[0], Spaces: spaces, Otp: otp},
			})

			return core.commandError(err, "grant", args[0])
		},
	}

	cmd.Flags().StringArrayVar(&spaces, "space", nil, "Space ID (repeat for each Space)")
	cmd.Flags().BoolVar(&otp, "otp", false, "grant access to one-time codes")

	return cmd
}

func newGrantsRemoveCommand(root *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "rm <id>",
		Short: "Remove a grant",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			client := inbiev1connect.NewConfigServiceClient(core.client)
			_, err = client.DeleteGrant(cmd.Context(), &inbiev1.DeleteGrantRequest{Id: args[0]})

			return core.commandError(err, "grant", args[0])
		},
	}
}
