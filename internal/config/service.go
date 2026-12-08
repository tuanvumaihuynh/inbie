package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/pelletier/go-toml/v2"
)

var (
	// ErrInvalid is returned by a write when the file does not parse, or when the edits
	// would leave it with an error.
	ErrInvalid = errors.New("config has errors")

	// ErrNotEditable is returned by a put or delete of a rule written as dotted keys or an
	// inline table, which the editor does not change.
	ErrNotEditable = errors.New("written as dotted keys or an inline table")

	// ErrFileChanged is returned by a write when the file kept changing on disk while the
	// write ran.
	ErrFileChanged = errors.New("the config file kept changing during the write; try again")
)

const (
	reloadDelay = 100 * time.Millisecond

	// maxWriteAttempts bounds how often a write starts over because the file changed on
	// disk between reading it and replacing it.
	maxWriteAttempts = 3
)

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

	// beforeReplace lets tests change the file right before a write replaces it.
	beforeReplace func()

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

// Loaded is the state after a load of the file: the last config that loaded without
// errors, and the problems of that load.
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

// Subscribe returns a channel that holds the current state at once and then the latest
// state after each load. A subscriber that falls behind gets only the newest state, so it
// may miss a load. The subscription ends and the channel closes when ctx ends.
func (s *Service) Subscribe(ctx context.Context) <-chan Loaded {
	ch := make(chan Loaded, 1)

	s.mu.Lock()
	ch <- Loaded{Config: s.current, Problems: s.problems}
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()

	context.AfterFunc(ctx, func() {
		s.mu.Lock()
		delete(s.subscribers, ch)
		s.mu.Unlock()

		close(ch)
	})

	return ch
}

// Write applies the edits to the file as it is on disk now and replaces it in one step.
// It writes nothing when the result would have an error.
func (s *Service) Write(ctx context.Context, edits ...Edit) error {
	return s.edit(ctx, func(*Config, *document) ([]Edit, error) {
		return edits, nil
	})
}

// PutSpace writes the Space, replacing every field of one with the same ID. A Space
// can go only inside a top-level Space, and one that holds Spaces cannot go inside
// another.
func (s *Service) PutSpace(ctx context.Context, space Space) error {
	return s.edit(ctx, func(cfg *Config, doc *document) ([]Edit, error) {
		if cfg != nil {
			next := *cfg
			next.Spaces = maps.Clone(cfg.Spaces)
			if next.Spaces == nil {
				next.Spaces = map[string]Space{}
			}
			next.Spaces[space.ID] = space

			if message := checkParent(next, space.ID, next.InnerSpaces(space.ID)); message != "" {
				return nil, invalid([]Problem{{
					Severity: SeverityError,
					Message:  fmt.Sprintf("space %q: %s", space.ID, message),
				}})
			}
		}

		return putEdits(cfg, doc, "spaces", space.ID, space.values(), func(cfg Config) []KeyValue {
			return cfg.Spaces[space.ID].values()
		})
	})
}

// DeleteSpaceParams names the Space to delete and what happens to the Spaces inside it.
type DeleteSpaceParams struct {
	ID string
	// DeleteInner deletes the Spaces inside it too; otherwise they move to the top level.
	DeleteInner bool
}

// DeleteSpace removes the Space with the ID, and either removes the Spaces inside it or
// moves them to the top level.
func (s *Service) DeleteSpace(ctx context.Context, params DeleteSpaceParams) error {
	return s.edit(ctx, func(cfg *Config, doc *document) ([]Edit, error) {
		if err := editable(doc, "spaces", params.ID); err != nil {
			return nil, err
		}

		var inner []string
		if cfg != nil {
			inner = cfg.InnerSpaces(params.ID)
		}

		edits := []Edit{RemoveTable{Section: "spaces", ID: params.ID}}
		for _, id := range inner {
			if err := editable(doc, "spaces", id); err != nil {
				return nil, err
			}

			if params.DeleteInner {
				edits = append(edits, RemoveTable{Section: "spaces", ID: id})
			} else {
				edits = append(edits, RemoveKey{Section: "spaces", ID: id, Key: "parent"})
			}
		}

		return edits, nil
	})
}

// PutSplit writes the split, replacing every field of one with the same ID.
func (s *Service) PutSplit(ctx context.Context, split Split) error {
	return s.put(ctx, "splits", split.ID, split.values(), func(cfg Config) []KeyValue {
		return cfg.Splits[split.ID].values()
	})
}

// DeleteSplit removes the split with the ID.
func (s *Service) DeleteSplit(ctx context.Context, id string) error {
	return s.remove(ctx, "splits", id)
}

// PutGrant writes the grant, replacing every field of one with the same ID.
func (s *Service) PutGrant(ctx context.Context, grant Grant) error {
	return s.put(ctx, "grants", grant.ID, grant.values(), func(cfg Config) []KeyValue {
		return cfg.Grants[grant.ID].values()
	})
}

// DeleteGrant removes the grant with the ID.
func (s *Service) DeleteGrant(ctx context.Context, id string) error {
	return s.remove(ctx, "grants", id)
}

// put turns a whole item into edits. An existing table changes only the keys whose value
// differs, so the other lines keep their comments and layout; an empty value removes its
// key. A new ID appends a table with the values that are not empty. When the file does
// not decode, the current values are unknown and every key counts as changed.
func (s *Service) put(ctx context.Context, section, id string, values []KeyValue, valuesIn func(Config) []KeyValue) error {
	return s.edit(ctx, func(cfg *Config, doc *document) ([]Edit, error) {
		return putEdits(cfg, doc, section, id, values, valuesIn)
	})
}

func putEdits(cfg *Config, doc *document, section, id string, values []KeyValue, valuesIn func(Config) []KeyValue) ([]Edit, error) {
	if err := editable(doc, section, id); err != nil {
		return nil, err
	}

	if line, ok := doc.inlineSections[section]; ok {
		return nil, fmt.Errorf("%s is %w at line %d; edit it in the file", section, ErrNotEditable, line)
	}

	if doc.table(section, id) == nil {
		return []Edit{AddTable{Section: section, ID: id, Values: slices.DeleteFunc(slices.Clone(values), func(kv KeyValue) bool {
			return isEmpty(kv.Value)
		})}}, nil
	}

	var current []KeyValue
	if cfg != nil {
		current = valuesIn(*cfg)
	}

	var edits []Edit
	for i, kv := range values {
		switch {
		case current != nil && sameValue(kv.Value, current[i].Value):
		case isEmpty(kv.Value):
			edits = append(edits, RemoveKey{Section: section, ID: id, Key: kv.Key})
		default:
			edits = append(edits, SetValue{Section: section, ID: id, Key: kv.Key, Value: kv.Value})
		}
	}

	return edits, nil
}

func (s *Service) remove(ctx context.Context, section, id string) error {
	return s.edit(ctx, func(_ *Config, doc *document) ([]Edit, error) {
		if err := editable(doc, section, id); err != nil {
			return nil, err
		}

		return []Edit{RemoveTable{Section: section, ID: id}}, nil
	})
}

// editable refuses a rule written as dotted keys or an inline table. A put also refuses
// any rule of a section written as an inline table, where a new table cannot go; a delete
// of a rule that is not there stays not found.
func editable(doc *document, section, id string) error {
	if line, ok := doc.inlineRule(section, id); ok {
		return fmt.Errorf("%s %q is %w at line %d; edit it in the file", ruleNames[section], id, ErrNotEditable, line)
	}

	return nil
}

// edit reads the file, builds the edits from it, and replaces it with the result, all
// under the lock. When the file changes on disk before the replace, such as an editor
// saving it, the edits are built again on the new version.
func (s *Service) edit(ctx context.Context, build func(cfg *Config, doc *document) ([]Edit, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for attempt := range maxWriteAttempts {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("write config: %w", err)
		}

		if attempt > 0 {
			s.logger.InfoContext(ctx, "config file changed during a write, editing it again", slog.String("file", s.path))
		}

		data, err := readFile(s.path)
		if err != nil {
			return err
		}

		out, err := applyBuilt(data, build)
		if err != nil {
			return err
		}

		cfg, problems := Load(out)
		if HasError(problems) {
			return invalid(problems)
		}

		if s.loaded && bytes.Equal(out, data) && bytes.Equal(data, s.data) {
			return nil
		}

		replaced, err := s.replace(ctx, data, out)
		if err != nil {
			return err
		}

		if !replaced {
			continue
		}

		s.data, s.loaded = out, true
		s.current, s.problems = cfg, problems
		s.notify()

		s.logger.InfoContext(ctx, "config written", slog.String("file", s.path))

		return nil
	}

	return ErrFileChanged
}

// applyBuilt builds the edits from data and applies them. Only a syntax error stops it:
// a file with other problems takes edits, and the caller checks the result.
func applyBuilt(data []byte, build func(cfg *Config, doc *document) ([]Edit, error)) ([]byte, error) {
	doc, err := parse(data)
	if err != nil {
		if _, problems := Load(data); HasError(problems) {
			return nil, invalid(problems)
		}

		return nil, fmt.Errorf("parse config: %w", err)
	}

	var current *Config
	var cfg Config
	if toml.Unmarshal(data, &cfg) == nil {
		current = &cfg
	}

	edits, err := build(current, doc)
	if err != nil {
		return nil, err
	}

	out, err := Apply(data, edits...)
	if err != nil {
		return nil, fmt.Errorf("apply edits: %w", err)
	}

	return out, nil
}

func invalid(problems []Problem) error {
	return &InvalidError{Problems: problems}
}

// InvalidError is the ErrInvalid of a write, with the problems the file would have.
type InvalidError struct {
	Problems []Problem
}

func (e *InvalidError) Error() string {
	for _, p := range e.Problems {
		if p.Severity == SeverityError {
			return fmt.Sprintf("%s: %s", ErrInvalid, p)
		}
	}

	return ErrInvalid.Error()
}

func (e *InvalidError) Is(target error) bool {
	return target == ErrInvalid
}

// Message returns the first error's message alone, without its place in the file.
func (e *InvalidError) Message() string {
	for _, p := range e.Problems {
		if p.Severity == SeverityError {
			return p.Message
		}
	}

	return ErrInvalid.Error()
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
// load and skips straight to the newest state. The caller holds the lock, which makes it
// the only sender.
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

// replace writes out to a temporary file next to the config file and renames it into
// place, unless the file no longer holds before or ctx has ended. It reports whether it
// replaced the file.
func (s *Service) replace(ctx context.Context, before, out []byte) (bool, error) {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, fmt.Errorf("create config dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return false, fmt.Errorf("create temp config: %w", err)
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return false, fmt.Errorf("write temp config: %w", err)
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return false, fmt.Errorf("sync temp config: %w", err)
	}

	if err := tmp.Close(); err != nil {
		return false, fmt.Errorf("close temp config: %w", err)
	}

	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		return false, fmt.Errorf("chmod temp config: %w", err)
	}

	if s.beforeReplace != nil {
		s.beforeReplace()
	}

	current, err := readFile(s.path)
	if err != nil {
		return false, err
	}

	if !bytes.Equal(current, before) {
		return false, nil
	}

	if err := ctx.Err(); err != nil {
		return false, fmt.Errorf("write config: %w", err)
	}

	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return false, fmt.Errorf("replace config: %w", err)
	}

	return true, nil
}
