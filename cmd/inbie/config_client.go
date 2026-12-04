package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"text/tabwriter"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/tuanvumaihuynh/inbie/internal/socket"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

type coreClient struct {
	client     *connect.Client
	socketPath string
}

func newCoreClient(root *rootOptions) (*coreClient, error) {
	path, err := resolveSocketPath(root)
	if err != nil {
		return nil, fmt.Errorf("resolve socket path: %w", err)
	}

	transport := connecthttp.NewTransport(socket.NewHTTPClient(path), socket.BaseURL)
	return &coreClient{client: connect.NewClient(transport), socketPath: path}, nil
}

func (c *coreClient) getConfig(ctx context.Context) (*inbiev1.Config, error) {
	client := inbiev1connect.NewConfigServiceClient(c.client)
	res, err := client.GetConfig(ctx, &inbiev1.GetConfigRequest{})
	if err != nil {
		return nil, c.commandError(err, "", "")
	}

	return res.GetConfig(), nil
}

type commandError string

func (e commandError) Error() string { return string(e) }

func (c *coreClient) commandError(err error, kind, id string) error {
	if err == nil {
		return nil
	}

	var dialErr *net.OpError
	if errors.As(err, &dialErr) && dialErr.Op == "dial" &&
		(errors.Is(dialErr, syscall.ENOENT) || errors.Is(dialErr, syscall.ECONNREFUSED)) {
		return commandError(fmt.Sprintf("inbie core is not running at %s; start it with %q", c.socketPath, "inbie server run"))
	}

	var rpcErr *connect.Error
	if !errors.As(err, &rpcErr) {
		return fmt.Errorf("contact core: %w", err)
	}

	switch rpcErr.Code() {
	case connect.CodeNotFound:
		if kind != "" {
			return commandError(fmt.Sprintf("no %s %q", kind, id))
		}
	case connect.CodeAborted:
		return commandError("config changed during the edit; try again")
	}

	return commandError(rpcErr.Message())
}

func printRows[T proto.Message](out io.Writer, json bool, header string, items []T, row func(T) string) error {
	if json {
		for _, item := range items {
			if err := printJSON(out, item); err != nil {
				return err
			}
		}

		return nil
	}

	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(table, header); err != nil {
		return fmt.Errorf("write header: %w", err)
	}

	for _, item := range items {
		if _, err := fmt.Fprintln(table, row(item)); err != nil {
			return fmt.Errorf("write row: %w", err)
		}
	}

	if err := table.Flush(); err != nil {
		return fmt.Errorf("write table: %w", err)
	}

	return nil
}

func printJSON(out io.Writer, msg proto.Message) error {
	data, err := protojson.Marshal(msg)
	if err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}

	if _, err := fmt.Fprintln(out, string(data)); err != nil {
		return fmt.Errorf("write JSON: %w", err)
	}

	return nil
}
