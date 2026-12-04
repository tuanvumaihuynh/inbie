package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/pelletier/go-toml/v2"
)

// ErrInvalid is returned by a write when the file has an error that stops the edit, or
// when the edits would leave it with one.
var ErrInvalid = errors.New("config has errors")

const reloadDelay = 100 * time.Millisecond

// Service owns config.toml: it loads the file, writes the app's edits to it, and loads
// it again whenever it changes on disk. It keeps the last config that loaded without
// errors.
type Service struct {
	path   string
	logger *slog.Logger

	mu          sync.Mutex
	data        []byte
	loaded      bool
	current     Config
	problems    []Problem
	subscribers map[chan Loaded]struct{}

	stopped  chan struct{}
	stopOnce sync.Once
}

// New creates the config service for the file at path.
func New(path string, logger *slog.Logger) *Service {
	return &Service{
		path:        path,
		logger:      logger,
		subscribers: map[chan Loaded]struct{}{},
		stopped:     make(chan struct{}),
	}
}

// Loaded is the state after one load of the file: the last config that loaded without
// errors, and the problems of this load.
type Loaded struct {
	Config   Config
	Problems []Problem
}

// Load reads the file once. A missing file is an empty config; a file with problems is
// logged and, when they are errors, leaves the current config as it was. A file that has
// not changed since the last load or write is not loaded again.
func (s *Service) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := readFile(s.path)
	if err != nil {
		return err
	}

	if s.loaded && bytes.Equal(data, s.data) {
		return nil
	}

	s.store(ctx, data)

	return nil
}

// Path returns the path of the config file.
func (s *Service) Path() string {
	return s.path
}

// Current returns the last config that loaded without errors, and the problems of the
// last load.
func (s *Service) Current() (Config, []Problem) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.current, s.problems
}

// Subscribe returns a channel that holds the current state at once and then receives
// the state after each load, and a function that unsubscribes and closes the channel.
func (s *Service) Subscribe() (<-chan Loaded, func()) {
	ch := make(chan Loaded, 1)

	s.mu.Lock()
	ch <- Loaded{Config: s.current, Problems: s.problems}
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subscribers, ch)
			s.mu.Unlock()

			close(ch)
		})
	}

	return ch, unsubscribe
}

// Write applies the edits to the file as it is on disk now and replaces it in one step.
// It writes nothing when the result would have an error.
func (s *Service) Write(edits ...Edit) error {
	return s.edit(func(Config, *document) []Edit {
		return edits
	})
}

// PutSpace writes the Space with the ID, replacing every field of one that exists.
func (s *Service) PutSpace(id string, space Space) error {
	return s.put("spaces", id, space.values(), func(cfg Config) []KeyValue {
		return cfg.Spaces[id].values()
	})
}

// DeleteSpace removes the Space with the ID.
func (s *Service) DeleteSpace(id string) error {
	return s.Write(RemoveTable{Section: "spaces", ID: id})
}

// PutSplit writes the split with the ID, replacing every field of one that exists.
func (s *Service) PutSplit(id string, split Split) error {
	return s.put("splits", id, split.values(), func(cfg Config) []KeyValue {
		return cfg.Splits[id].values()
	})
}

// DeleteSplit removes the split with the ID.
func (s *Service) DeleteSplit(id string) error {
	return s.Write(RemoveTable{Section: "splits", ID: id})
}

// PutGrant writes the grant with the ID, replacing every field of one that exists.
func (s *Service) PutGrant(id string, grant Grant) error {
	return s.put("grants", id, grant.values(), func(cfg Config) []KeyValue {
		return cfg.Grants[id].values()
	})
}

// DeleteGrant removes the grant with the ID.
func (s *Service) DeleteGrant(id string) error {
	return s.Write(RemoveTable{Section: "grants", ID: id})
}

// put turns a whole item into edits. An existing table changes only the keys whose value
// differs, so the other lines keep their comments and layout; an empty value removes its
// key. A new ID appends a table with the values that are not empty.
func (s *Service) put(section, id string, values []KeyValue, valuesIn func(Config) []KeyValue) error {
	return s.edit(func(cfg Config, doc *document) []Edit {
		if doc.table(section, id) == nil {
			return []Edit{AddTable{Section: section, ID: id, Values: slices.DeleteFunc(values, func(kv KeyValue) bool {
				return isEmpty(kv.Value)
			})}}
		}

		current := valuesIn(cfg)

		var edits []Edit
		for i, kv := range values {
			switch {
			case sameValue(kv.Value, current[i].Value):
			case isEmpty(kv.Value):
				edits = append(edits, RemoveKey{Section: section, ID: id, Key: kv.Key})
			default:
				edits = append(edits, SetValue{Section: section, ID: id, Key: kv.Key, Value: kv.Value})
			}
		}

		return edits
	})
}

// edit reads the file, builds the edits from it, and writes the result. The file is read
// and replaced under the lock, so an edit always lands on the newest version.
func (s *Service) edit(build func(cfg Config, doc *document) []Edit) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := readFile(s.path)
	if err != nil {
		return err
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		_, problems := Load(data)
		return invalid(problems)
	}

	doc, err := parse(data)
	if err != nil {
		return err
	}

	out, err := Apply(data, build(cfg, doc)...)
	if err != nil {
		return fmt.Errorf("apply edits: %w", err)
	}

	cfg, problems := Load(out)
	if HasError(problems) {
		return invalid(problems)
	}

	if s.loaded && bytes.Equal(out, data) && bytes.Equal(data, s.data) {
		return nil
	}

	if err := writeFile(s.path, out); err != nil {
		return err
	}

	s.data, s.loaded = out, true
	s.current, s.problems = cfg, problems
	s.notify()

	return nil
}

func invalid(problems []Problem) error {
	for _, p := range problems {
		if p.Severity == SeverityError {
			return fmt.Errorf("%w: %s", ErrInvalid, p)
		}
	}

	return ErrInvalid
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

// store keeps the result of a load and tells the subscribers. The caller holds the lock.
func (s *Service) store(ctx context.Context, data []byte) {
	cfg, problems := Load(data)

	s.data, s.loaded = data, true
	s.problems = problems
	if !HasError(problems) {
		s.current = cfg
	}
	s.notify()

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

// notify sends the current state to every subscriber. A subscriber's channel holds only
// the latest state: one it has not read yet is replaced, so a slow reader never blocks a
// load and skips straight to the newest config. The caller holds the lock, which makes
// it the only sender.
func (s *Service) notify() {
	loaded := Loaded{Config: s.current, Problems: s.problems}
	for ch := range s.subscribers {
		select {
		case <-ch:
		default:
		}
		ch <- loaded
	}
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
