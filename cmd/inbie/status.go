package main

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/spf13/cobra"

	"github.com/tuanvumaihuynh/inbie/internal/socket"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

const statusTimeout = 3 * time.Second

func newStatusCommand(root *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show whether the core is running",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(cmd.Context(), root)
		},
	}
}

func runStatus(ctx context.Context, root *rootOptions) error {
	socketPath, err := resolveSocketPath(root)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()

	transport := connecthttp.NewTransport(socket.NewHTTPClient(socketPath), socket.BaseURL)
	client := inbiev1connect.NewCoreServiceClient(connect.NewClient(transport))

	res, err := client.GetVersion(ctx, &inbiev1.GetVersionRequest{})
	if err != nil {
		return fmt.Errorf("the core is not running at %s: %w", socketPath, err)
	}

	fmt.Printf("core:    running\n")
	fmt.Printf("version: %s\n", res.GetVersion())
	fmt.Printf("socket:  %s\n", socketPath)

	return nil
}
