package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/tuanvumaihuynh/inbie/internal/api"
	"github.com/tuanvumaihuynh/inbie/internal/autoconfig"
	"github.com/tuanvumaihuynh/inbie/internal/build"
	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/keychain"
	"github.com/tuanvumaihuynh/inbie/internal/log"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
	"github.com/tuanvumaihuynh/inbie/pkg/service"
)

// The database and the attachment cache in the data directory.
const (
	databaseFile  = "inbie.db"
	attachmentDir = "attachments"
)

type serverRunOptions struct {
	configPath          string
	dataDir             string
	keychainAccessGroup string
	logLevel            slog.Level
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
	cmd.Flags().StringVar(&opts.dataDir, "data-dir", "", "directory of the database and the attachment cache (default ~/Library/Application Support/Inbie)")
	cmd.Flags().StringVar(&opts.keychainAccessGroup, "keychain-access-group", "", "keychain access group of a signed build; without it passwords go to the login keychain")
	cmd.Flags().TextVar(&opts.logLevel, "log-level", slog.LevelInfo, "lowest level written: debug, info, warn, or error")

	return cmd
}

func runServer(ctx context.Context, root *rootOptions, opts serverRunOptions) (err error) {
	socketPath, err := resolveSocketPath(root)
	if err != nil {
		return err
	}

	configPath, err := resolveConfigPath(opts.configPath)
	if err != nil {
		return err
	}

	dataDir, err := resolveDataDir(opts.dataDir)
	if err != nil {
		return err
	}

	syncCfg := inbiesync.Config{
		HeaderBatchSize: inbiesync.DefaultHeaderBatchSize,
		PollInterval:    inbiesync.DefaultPollInterval,
		BodyLimit:       inbiesync.DefaultBodyLimit,
		MinRetryDelay:   inbiesync.DefaultMinRetryDelay,
		MaxRetryDelay:   inbiesync.DefaultMaxRetryDelay,
		AttachmentDir:   filepath.Join(dataDir, attachmentDir),
	}
	if err := syncCfg.Validate(); err != nil {
		return fmt.Errorf("check sync config: %w", err)
	}

	logger := log.NewLogger(opts.logLevel)

	configService := config.New(configPath, logger)
	if err := configService.Load(ctx); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	db, err := openDatabase(ctx, dataDir)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close database: %w", closeErr))
		}
	}()

	var keychainOpts []keychain.Option
	if opts.keychainAccessGroup != "" {
		keychainOpts = append(keychainOpts, keychain.AccessGroup(opts.keychainAccessGroup))
	}

	accountKeychain, err := keychain.New(account.KeychainService, keychainOpts...)
	if err != nil {
		return fmt.Errorf("open keychain: %w", err)
	}

	imapDialer, err := imap.NewDialer()
	if err != nil {
		return fmt.Errorf("create imap dialer: %w", err)
	}

	smtpDialer, err := smtp.NewDialer()
	if err != nil {
		return fmt.Errorf("create smtp dialer: %w", err)
	}

	accountStore := sqlite.NewAccountStore(db, gen.Queries{})
	mailboxStore := sqlite.NewMailboxStore(db, gen.Queries{})
	messageStore := sqlite.NewMessageStore(db, gen.Queries{})
	outboxStore := sqlite.NewOutboxStore(db, gen.Queries{})

	syncService := inbiesync.New(
		syncCfg,
		logger,
		accountStore,
		mailboxStore,
		messageStore,
		outboxStore,
		accountKeychain,
		inbiesync.IMAPDialer{Dialer: imapDialer},
		smtpDialer,
	)

	accountService := account.New(
		accountStore,
		accountKeychain,
		imapDialer,
		smtpDialer,
		autoconfig.New(&http.Client{CheckRedirect: autoconfig.HTTPSOnlyRedirect}, net.DefaultResolver),
		syncService,
	)

	mailService := mail.New(
		logger,
		sqlite.NewSearchStore(db),
		messageStore,
		mailboxStore,
		accountStore,
		outboxStore,
		sqlite.NewRemoteContentStore(db, gen.Queries{}),
		configService,
		syncService,
	)

	apiService := api.New(
		api.Config{SocketPath: socketPath},
		logger,
		configService,
		accountService,
		mailService,
		syncService,
	)

	manager := service.NewManager(
		configService,
		syncService,
		apiService,
	)

	attrs := []slog.Attr{
		slog.String("version", build.Version),
		slog.String("commit", build.Commit),
		slog.String("config", configPath),
		slog.String("data_dir", dataDir),
	}
	if opts.keychainAccessGroup != "" {
		attrs = append(attrs,
			slog.String("keychain", "data protection"),
			slog.String("keychain_access_group", opts.keychainAccessGroup),
		)
	} else {
		attrs = append(attrs, slog.String("keychain", "login"))
	}

	logger.LogAttrs(ctx, slog.LevelInfo, "server is started", attrs...)

	if err := manager.Run(ctx); err != nil {
		return fmt.Errorf("run services: %w", err)
	}

	logger.InfoContext(ctx, "server is stopped")

	return nil
}

// openDatabase opens the database in dataDir, creating the directory and the file when
// missing, and migrates it.
func openDatabase(ctx context.Context, dataDir string) (*sqlite.DB, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	db, err := sqlite.Open(ctx, filepath.Join(dataDir, databaseFile))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := sqlite.Migrate(ctx, db); err != nil {
		err = fmt.Errorf("migrate database: %w", err)
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close database: %w", closeErr))
		}

		return nil, err
	}

	return db, nil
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

func resolveDataDir(dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("user config dir: %w", err)
	}

	return filepath.Join(configDir, "Inbie"), nil
}
