package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"

	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

func newEventsCommand(root *rootOptions) *cobra.Command {
	var json bool
	cmd := &cobra.Command{
		Use:   "events",
		Short: "Watch config changes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()

			core, err := newCoreClient(root)
			if err != nil {
				return err
			}

			return runEvents(ctx, core, cmd.OutOrStdout(), json)
		},
	}

	cmd.Flags().BoolVar(&json, "json", false, "print one JSON object per event")

	return cmd
}

func runEvents(ctx context.Context, core *coreClient, out io.Writer, json bool) error {
	client := inbiev1connect.NewEventServiceClient(core.client)
	stream, err := client.StreamEvents(ctx, &inbiev1.StreamEventsRequest{})
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil
		}

		return core.commandError(err, "", "")
	}
	defer stream.Close()

	for {
		event, err := stream.Receive()
		if errors.Is(err, io.EOF) || errors.Is(ctx.Err(), context.Canceled) {
			return nil
		}

		if err != nil {
			return core.commandError(err, "", "")
		}

		if err := printEvent(out, event, json); err != nil {
			return err
		}
	}
}

func printEvent(out io.Writer, event *inbiev1.StreamEventsResponse, json bool) error {
	if json {
		return printJSON(out, event)
	}

	loaded := event.GetConfigLoaded()
	cfg := loaded.GetConfig()
	var line strings.Builder
	fmt.Fprintf(&line, "config loaded %q (%d spaces, %d splits, %d grants)",
		loaded.GetPath(), len(cfg.GetSpaces()), len(cfg.GetSplits()), len(cfg.GetGrants()))

	for _, problem := range loaded.GetProblems() {
		fmt.Fprintf(&line, " %d:%d %q", problem.GetLine(), problem.GetColumn(), problem.GetMessage())
	}

	if _, err := fmt.Fprintln(out, line.String()); err != nil {
		return fmt.Errorf("write event: %w", err)
	}

	return nil
}
