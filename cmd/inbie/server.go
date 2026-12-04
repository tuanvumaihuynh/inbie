package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/tuanvumaihuynh/inbie/internal/api"
	"github.com/tuanvumaihuynh/inbie/internal/build"
	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/log"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	"github.com/tuanvumaihuynh/inbie/pkg/service"
)

type serverRunOptions struct {
	configPath string
	logLevel   slog.Level
}

func newServerCommand(root *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Manage the core",
	}

	cmd.AddCommand(newServerRunCommand(root))

	return cmd
}

func newServerRunCommand(root *rootOptions) *cobra.Command {
	var opts serverRunOptions

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the core in the foreground",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runServer(cmd.Context(), root, opts)
		},
	}

	cmd.Flags().StringVar(&opts.configPath, "config", "", "path of the config file (default ~/.config/inbie/config.toml)")
	cmd.Flags().TextVar(&opts.logLevel, "log-level", slog.LevelInfo, "lowest level written: debug, info, warn, or error")

	return cmd
}

func runServer(ctx context.Context, root *rootOptions, opts serverRunOptions) error {
	socketPath, err := resolveSocketPath(root)
	if err != nil {
		return err
	}

	configPath, err := resolveConfigPath(opts.configPath)
	if err != nil {
		return err
	}

	logger := log.NewLogger(opts.logLevel)

	configService := config.New(configPath, logger)
	if err := configService.Load(ctx); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	apiService := api.New(
		api.Config{SocketPath: socketPath},
		logger,
		configService,
	)

	manager := service.NewManager(
		configService,
		apiService,
	)

	logger.InfoContext(ctx, "server is started",
		slog.String("version", build.Version),
		slog.String("commit", build.Commit),
		slog.String("config", configPath),
	)

	if err := manager.Run(ctx); err != nil {
		return fmt.Errorf("run services: %w", err)
	}

	logger.InfoContext(ctx, "server is stopped")

	return nil
}

func resolveSocketPath(root *rootOptions) (string, error) {
	if root.socketPath != "" {
		return root.socketPath, nil
	}

	path, err := socket.DefaultPath()
	if err != nil {
		return "", fmt.Errorf("default socket path: %w", err)
	}

	return path, nil
}

func resolveConfigPath(path string) (string, error) {
	if path != "" {
		return path, nil
	}

	path, err := config.DefaultPath()
	if err != nil {
		return "", fmt.Errorf("default config path: %w", err)
	}

	return path, nil
}
