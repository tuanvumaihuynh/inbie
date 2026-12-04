package config

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// ErrInvalid is returned by Write when the edits would leave the file with an error.
var ErrInvalid = errors.New("config has errors")

const reloadDelay = 100 * time.Millisecond

// Service owns config.toml: it loads the file, writes the app's edits to it, and loads
// it again whenever it changes on disk. It keeps the last config that loaded without
// errors.
type Service struct {
	path   string
	logger *slog.Logger

	mu       sync.Mutex
	current  Config
	problems []Problem

	stopped  chan struct{}
	stopOnce sync.Once
}

// New creates the config service for the file at path.
func New(path string, logger *slog.Logger) *Service {
	return &Service{
		path:    path,
		logger:  logger,
		stopped: make(chan struct{}),
	}
}

// Load reads the file once. A missing file is an empty config; a file with problems is
// logged and, when they are errors, leaves the current config as it was.
func (s *Service) Load(ctx context.Context) error {
	data, err := readFile(s.path)
	if err != nil {
		return err
	}

	s.store(ctx, data)

	return nil
}

// Current returns the last config that loaded without errors, and the problems of the
// last load.
func (s *Service) Current() (Config, []Problem) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.current, s.problems
}

// Write applies the edits to the file as it is on disk now and replaces it in one step.
// It writes nothing when the result would have an error.
func (s *Service) Write(edits ...Edit) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := readFile(s.path)
	if err != nil {
		return err
	}

	out, err := Apply(data, edits...)
	if err != nil {
		return fmt.Errorf("apply edits: %w", err)
	}

	cfg, problems := Load(out)
	if HasError(problems) {
		return fmt.Errorf("%w: %s", ErrInvalid, problems[0])
	}

	if err := writeFile(s.path, out); err != nil {
		return err
	}

	s.current, s.problems = cfg, problems

	return nil
}

// Run watches the file's folder until Stop is called or ctx ends. It watches the folder
// rather than the file, because editors save by writing a new file and renaming it.
func (s *Service) Run(ctx context.Context) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("new watcher: %w", err)
	}
	defer watcher.Close()

	if err := watcher.Add(dir); err != nil {
		return fmt.Errorf("watch config dir: %w", err)
	}

	reload := time.NewTimer(0)
	<-reload.C

	for {
		select {
		case <-s.stopped:
			return nil
		case <-ctx.Done():
			return nil
		case event := <-watcher.Events:
			if filepath.Clean(event.Name) == filepath.Clean(s.path) {
				reload.Reset(reloadDelay)
			}
		case err := <-watcher.Errors:
			s.logger.WarnContext(ctx, "config watcher failed", slog.Any("error", err))
		case <-reload.C:
			if err := s.Load(ctx); err != nil {
				s.logger.WarnContext(ctx, "reload config", slog.Any("error", err))
			}
		}
	}
}

// Stop ends Run. It is safe to call more than once, and before Run.
func (s *Service) Stop() {
	s.stopOnce.Do(func() { close(s.stopped) })
}

func (s *Service) store(ctx context.Context, data []byte) {
	cfg, problems := Load(data)

	s.mu.Lock()
	s.problems = problems
	if !HasError(problems) {
		s.current = cfg
	}
	s.mu.Unlock()

	for _, p := range problems {
		s.logger.WarnContext(ctx, "config problem",
			slog.String("file", s.path),
			slog.String("problem", p.String()),
		)
	}

	if HasError(problems) {
		s.logger.WarnContext(ctx, "keeping the last good config", slog.String("file", s.path))
		return
	}

	s.logger.InfoContext(ctx, "config loaded",
		slog.String("file", s.path),
		slog.Int("spaces", len(cfg.Spaces)),
		slog.Int("splits", len(cfg.Splits)),
		slog.Int("grants", len(cfg.Grants)),
	)
}

// ReadFile reads the config file. A missing file reads as empty.
func ReadFile(path string) ([]byte, error) {
	return readFile(path)
}

func readFile(path string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return nil, fmt.Errorf("read config: %w", err)
	}

	return data, nil
}

func writeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp config: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}

	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return fmt.Errorf("chmod temp config: %w", err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}

	return nil
}
