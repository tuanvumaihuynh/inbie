package config_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
)

func newService(t *testing.T, data string) (*config.Service, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "inbie", "config.toml")
	if data != "" {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	}

	service := config.New(path, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, service.Load(context.Background()))

	return service, path
}

func TestServiceLoadsMissingFileAsEmpty(t *testing.T) {
	service, _ := newService(t, "")

	cfg, problems := service.Current()
	require.Empty(t, problems)
	require.Equal(t, config.Config{}, cfg)
}

func TestServiceWriteEditsTheFile(t *testing.T) {
	service, path := newService(t, "# mine\n")

	err := service.Write(context.Background(), config.AddTable{Section: "spaces", ID: "work", Values: []config.KeyValue{
		{Key: "color", Value: "blue"},
		{Key: "aliases", Value: []string{"a@x.com"}},
	}})
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "# mine\n\n[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n", string(data))

	cfg, _ := service.Current()
	require.Contains(t, cfg.Spaces, "work")
}

func TestServiceWriteRefusesAnInvalidResult(t *testing.T) {
	service, path := newService(t, "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n")

	err := service.Write(context.Background(), config.SetValue{Section: "spaces", ID: "work", Key: "color", Value: "mauve"})
	require.ErrorIs(t, err, config.ErrInvalid)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), `color = "blue"`)
}

func TestServiceKeepsLastGoodConfigOnError(t *testing.T) {
	service, path := newService(t, "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n")

	require.NoError(t, os.WriteFile(path, []byte("[spaces.work]\ncolor = \n"), 0o600))
	require.NoError(t, service.Load(context.Background()))

	cfg, problems := service.Current()
	require.True(t, config.HasError(problems))
	require.Contains(t, cfg.Spaces, "work")
}

func TestServiceReloadsWhenTheFileChanges(t *testing.T) {
	service, path := newService(t, "")

	done := make(chan error, 1)
	go func() {
		done <- service.Run(context.Background())
	}()
	t.Cleanup(func() {
		service.Stop()
		require.NoError(t, <-done)
	})

	// Each try writes again, because the watcher may start after the first write. The
	// tick is longer than the reload delay, so a write never postpones the reload forever.
	require.Eventually(t, func() bool {
		if err := os.WriteFile(path, []byte("[splits.feeds]\nfrom = [\"a@b.com\"]\n"), 0o600); err != nil {
			return false
		}

		cfg, _ := service.Current()
		return len(cfg.Splits) == 1
	}, 5*time.Second, 300*time.Millisecond)
}

func TestServicePutAndDelete(t *testing.T) {
	const file = "# Work mail.\n" +
		"[spaces.work]\n" +
		"color = \"blue\" # team color\n" +
		"symbol = \"briefcase\"\n" +
		"aliases = [\n" +
		"  \"a@x.com\", # main\n" +
		"]\n" +
		"\n" +
		"# Old side project.\n" +
		"[spaces.side]\n" +
		"color = \"red\"\n" +
		"aliases = [\"b@x.com\"]\n" +
		"\n" +
		"[grants.agent]\n" +
		"spaces = [\"work\"]\n" +
		"otp = true\n"

	tests := []struct {
		name  string
		write func(s *config.Service) error
		want  string
	}{
		{
			name: "put an existing space changes only its changed keys",
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "work", Color: "green", Symbol: "briefcase", Aliases: []string{"a@x.com"}})
			},
			want: strings.Replace(file, `color = "blue" # team color`, `color = "green" # team color`, 1),
		},
		{
			name: "put a new alias keeps the comments in the list",
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "work", Color: "blue", Symbol: "briefcase", Aliases: []string{"a@x.com", "c@x.com"}})
			},
			want: strings.Replace(file, "  \"a@x.com\", # main\n", "  \"a@x.com\", # main\n  \"c@x.com\",\n", 1),
		},
		{
			name: "put an empty field removes its key",
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "work", Color: "blue", Aliases: []string{"a@x.com"}})
			},
			want: strings.Replace(file, "symbol = \"briefcase\"\n", "", 1),
		},
		{
			name: "put a missing key adds it after the last key",
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "side", Color: "red", Symbol: "house", Aliases: []string{"b@x.com"}})
			},
			want: strings.Replace(file, "aliases = [\"b@x.com\"]\n", "aliases = [\"b@x.com\"]\nsymbol = \"house\"\n", 1),
		},
		{
			name: "put a new space appends a table without its empty fields",
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "home", Color: "teal", Aliases: []string{"c@x.com"}})
			},
			want: file + "\n[spaces.home]\ncolor = \"teal\"\naliases = [\"c@x.com\"]\n",
		},
		{
			name: "put a new split",
			write: func(s *config.Service) error {
				return s.PutSplit(context.Background(), config.Split{ID: "feeds", From: []string{"*@substack.com"}})
			},
			want: file + "\n[splits.feeds]\nfrom = [\"*@substack.com\"]\n",
		},
		{
			name: "put a grant with otp off removes the key",
			write: func(s *config.Service) error {
				return s.PutGrant(context.Background(), config.Grant{ID: "agent", Spaces: []string{"work", "side"}})
			},
			want: strings.Replace(file, "spaces = [\"work\"]\notp = true\n", "spaces = [\"work\", \"side\"]\n", 1),
		},
		{
			name: "put the same values changes nothing",
			write: func(s *config.Service) error {
				return s.PutGrant(context.Background(), config.Grant{ID: "agent", Spaces: []string{"work"}, OTP: true})
			},
			want: file,
		},
		{
			name: "delete a space removes its table and comment",
			write: func(s *config.Service) error {
				return s.DeleteSpace(context.Background(), config.DeleteSpaceParams{ID: "side"})
			},
			want: strings.Replace(file, "# Old side project.\n[spaces.side]\ncolor = \"red\"\naliases = [\"b@x.com\"]\n\n", "", 1),
		},
		{
			name: "delete the last table",
			write: func(s *config.Service) error {
				return s.DeleteGrant(context.Background(), "agent")
			},
			want: strings.TrimSuffix(file, "\n[grants.agent]\nspaces = [\"work\"]\notp = true\n"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, path := newService(t, file)

			require.NoError(t, tt.write(service))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tt.want, string(data))

			_, problems := config.Load(data)
			require.Empty(t, problems)
		})
	}
}

func TestServicePutAndDeleteFailures(t *testing.T) {
	const file = "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n\n[grants.agent]\nspaces = [\"work\"]\n"

	tests := []struct {
		name    string
		data    string
		write   func(s *config.Service) error
		want    error
		message string
	}{
		{
			name: "put a space with a bad color",
			data: file,
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "work", Color: "mauve", Aliases: []string{"a@x.com"}})
			},
			want: config.ErrInvalid,
		},
		{
			name: "put a space with a bad ID",
			data: file,
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "Work Mail", Color: "blue", Aliases: []string{"b@x.com"}})
			},
			want: config.ErrInvalid,
		},
		{
			name: "delete a space a grant uses",
			data: file,
			write: func(s *config.Service) error {
				return s.DeleteSpace(context.Background(), config.DeleteSpaceParams{ID: "work"})
			},
			want: config.ErrInvalid,
		},
		{
			name: "delete a missing split",
			data: file,
			write: func(s *config.Service) error {
				return s.DeleteSplit(context.Background(), "feeds")
			},
			want: config.ErrTableNotFound,
		},
		{
			name: "put into a file that does not parse",
			data: "[spaces.work\ncolor = \"blue\"\n",
			write: func(s *config.Service) error {
				return s.PutSplit(context.Background(), config.Split{ID: "feeds", From: []string{"a@b.com"}})
			},
			want: config.ErrInvalid,
		},
		{
			name: "put a space written as dotted keys",
			data: "# mine\nspaces.work.color = \"blue\"\nspaces.work.aliases = [\"a@x.com\"]\n",
			write: func(s *config.Service) error {
				return s.PutSpace(context.Background(), config.Space{ID: "work", Color: "red", Aliases: []string{"a@x.com"}})
			},
			want:    config.ErrNotEditable,
			message: `space "work" is written as dotted keys or an inline table at line 2; edit it in the file`,
		},
		{
			name: "delete a split written as an inline table",
			data: "[splits]\nfeeds = { from = [\"a@b.com\"] }\n",
			write: func(s *config.Service) error {
				return s.DeleteSplit(context.Background(), "feeds")
			},
			want:    config.ErrNotEditable,
			message: `split "feeds" is written as dotted keys or an inline table at line 2; edit it in the file`,
		},
		{
			name: "delete a split inside a root inline table",
			data: "# mine\nsplits = { feeds = { from = [\"a@b.com\"] } }\n",
			write: func(s *config.Service) error {
				return s.DeleteSplit(context.Background(), "feeds")
			},
			want:    config.ErrNotEditable,
			message: `split "feeds" is written as dotted keys or an inline table at line 2; edit it in the file`,
		},
		{
			name: "put a split inside a root inline table",
			data: "# mine\nsplits = { feeds = { from = [\"a@b.com\"] } }\n",
			write: func(s *config.Service) error {
				return s.PutSplit(context.Background(), config.Split{ID: "feeds", From: []string{"b@b.com"}})
			},
			want:    config.ErrNotEditable,
			message: `split "feeds" is written as dotted keys or an inline table at line 2; edit it in the file`,
		},
		{
			name: "put a new split into a root inline section",
			data: "# mine\nsplits = { feeds = { from = [\"a@b.com\"] } }\n",
			write: func(s *config.Service) error {
				return s.PutSplit(context.Background(), config.Split{ID: "news", From: []string{"b@b.com"}})
			},
			want:    config.ErrNotEditable,
			message: "splits is written as dotted keys or an inline table at line 2; edit it in the file",
		},
		{
			name: "delete a missing split from a root inline section",
			data: "splits = { feeds = { from = [\"a@b.com\"] } }\n",
			write: func(s *config.Service) error {
				return s.DeleteSplit(context.Background(), "news")
			},
			want: config.ErrTableNotFound,
		},
		{
			name: "put a grant written as dotted keys under its section",
			data: "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n\n[grants]\nagent.spaces = [\"work\"]\n",
			write: func(s *config.Service) error {
				return s.PutGrant(context.Background(), config.Grant{ID: "agent", Spaces: []string{"work"}, OTP: true})
			},
			want: config.ErrNotEditable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, path := newService(t, tt.data)

			err := tt.write(service)
			require.ErrorIs(t, err, tt.want)
			if tt.message != "" {
				require.EqualError(t, err, tt.message)
			}

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tt.data, string(data))
		})
	}
}

func TestServiceSubscribe(t *testing.T) {
	service, _ := newService(t, "")

	ctx, cancel := context.WithCancel(context.Background())
	loads := service.Subscribe(ctx)

	first := <-loads
	require.Empty(t, first.Config.Spaces)

	require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: "feeds", From: []string{"a@b.com"}}))

	second := <-loads
	require.Contains(t, second.Config.Splits, "feeds")
	require.Equal(t, "feeds", second.Config.Splits["feeds"].ID)

	cancel()

	_, ok := <-loads
	require.False(t, ok)

	require.NoError(t, service.DeleteSplit(context.Background(), "feeds"))
}

func TestServiceSubscribeWithAnEndedContext(t *testing.T) {
	service, _ := newService(t, "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	loads := service.Subscribe(ctx)
	for range loads {
	}

	require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: "feeds", From: []string{"a@b.com"}}))
}

func TestServiceSubscribeKeepsOnlyTheLatestLoad(t *testing.T) {
	service, _ := newService(t, "")

	loads := service.Subscribe(t.Context())

	require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: "a", From: []string{"a@b.com"}}))
	require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: "b", From: []string{"b@b.com"}}))

	latest := <-loads
	require.Len(t, latest.Config.Splits, 2)
	require.Empty(t, loads)
}

func TestServiceSubscribeReceivesFileChanges(t *testing.T) {
	service, path := newService(t, "")

	loads := service.Subscribe(t.Context())
	<-loads

	done := make(chan error, 1)
	go func() {
		done <- service.Run(context.Background())
	}()
	t.Cleanup(func() {
		service.Stop()
		require.NoError(t, <-done)
	})

	// Each try writes again, because the watcher may start after the first write.
	var loaded config.Loaded
	require.Eventually(t, func() bool {
		if err := os.WriteFile(path, []byte("[splits.feeds]\nfrom = \n"), 0o600); err != nil {
			return false
		}

		select {
		case loaded = <-loads:
			return true
		default:
			return false
		}
	}, 5*time.Second, 300*time.Millisecond)

	require.True(t, config.HasError(loaded.Problems))
	require.Empty(t, loaded.Config.Splits)

	require.NoError(t, os.WriteFile(path, []byte("[splits.feeds]\nfrom = [\"a@b.com\"]\n"), 0o600))
	loaded = receive(t, loads)
	require.Empty(t, loaded.Problems)
	require.Len(t, loaded.Config.Splits, 1)

	// The watcher sees the service's own write too, but the file has not changed since,
	// so it sends no second load.
	require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: "news", From: []string{"b@b.com"}}))
	require.Len(t, (<-loads).Config.Splits, 2)
	require.Never(t, func() bool {
		return len(loads) > 0
	}, 500*time.Millisecond, 50*time.Millisecond)
}

// receive waits for the next load, failing the test after a few seconds.
func receive(t *testing.T, loads <-chan config.Loaded) config.Loaded {
	t.Helper()

	select {
	case loaded := <-loads:
		return loaded
	case <-time.After(5 * time.Second):
		t.Fatal("no load arrived")
		return config.Loaded{}
	}
}

func TestServiceEditsAFileWithValidationErrors(t *testing.T) {
	const file = "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n\n[grants.agent]\nspaces = [\"work\"]\notp = \"yes\"\n"

	tests := []struct {
		name  string
		write func(s *config.Service) error
		want  string
	}{
		{
			name: "delete the broken rule",
			write: func(s *config.Service) error {
				return s.DeleteGrant(context.Background(), "agent")
			},
			want: "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n",
		},
		{
			name: "put over the broken rule",
			write: func(s *config.Service) error {
				return s.PutGrant(context.Background(), config.Grant{ID: "agent", Spaces: []string{"work"}, OTP: true})
			},
			want: strings.Replace(file, `otp = "yes"`, "otp = true", 1),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, path := newService(t, file)

			_, problems := service.Current()
			require.True(t, config.HasError(problems))

			require.NoError(t, tt.write(service))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tt.want, string(data))

			_, problems = service.Current()
			require.Empty(t, problems)
		})
	}
}

func TestServiceWriteAppliesEditsToAFileSavedDuringIt(t *testing.T) {
	service, path := newService(t, "[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n")

	saves := 0
	config.SetBeforeReplace(service, func() {
		saves++
		if saves == 1 {
			require.NoError(t, os.WriteFile(path, []byte("# saved in an editor\n[spaces.work]\ncolor = \"blue\"\naliases = [\"a@x.com\"]\n"), 0o600))
		}
	})

	require.NoError(t, service.PutSpace(context.Background(), config.Space{ID: "work", Color: "green", Aliases: []string{"a@x.com"}}))
	require.Equal(t, 2, saves)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "# saved in an editor\n[spaces.work]\ncolor = \"green\"\naliases = [\"a@x.com\"]\n", string(data))
}

func TestServiceWriteGivesUpWhenTheFileKeepsChanging(t *testing.T) {
	service, path := newService(t, "")

	saves := 0
	config.SetBeforeReplace(service, func() {
		saves++
		require.NoError(t, os.WriteFile(path, fmt.Appendf(nil, "# save %d\n", saves), 0o600))
	})

	err := service.PutSplit(context.Background(), config.Split{ID: "feeds", From: []string{"a@b.com"}})
	require.ErrorIs(t, err, config.ErrFileChanged)
	require.Equal(t, 3, saves)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "# save 3\n", string(data))
}

func TestServiceSubscribeSeesEachLoadInOrder(t *testing.T) {
	service, _ := newService(t, "")

	loads := service.Subscribe(t.Context())
	require.Empty(t, (<-loads).Config.Splits)

	for i, id := range []string{"a", "b", "c"} {
		require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: id, From: []string{id + "@b.com"}}))

		loaded := <-loads
		require.Contains(t, loaded.Config.Splits, id)
		require.Len(t, loaded.Config.Splits, i+1)
	}
}

func TestServiceWriteStopsWhenTheContextEnds(t *testing.T) {
	service, path := newService(t, "# mine\n")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := service.PutSplit(ctx, config.Split{ID: "feeds", From: []string{"a@b.com"}})
	require.ErrorIs(t, err, context.Canceled)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "# mine\n", string(data))
}

func TestServiceWriteStopsRetryingWhenTheContextEnds(t *testing.T) {
	service, path := newService(t, "")

	ctx, cancel := context.WithCancel(context.Background())
	saves := 0
	config.SetBeforeReplace(service, func() {
		saves++
		cancel()
		require.NoError(t, os.WriteFile(path, []byte("# saved in an editor\n"), 0o600))
	})

	err := service.PutSplit(ctx, config.Split{ID: "feeds", From: []string{"a@b.com"}})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, saves)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "# saved in an editor\n", string(data))
}

func TestServiceWriteDoesNotCommitAfterTheContextEnds(t *testing.T) {
	service, path := newService(t, "# mine\n")

	ctx, cancel := context.WithCancel(context.Background())
	config.SetBeforeReplace(service, cancel)

	err := service.PutSplit(ctx, config.Split{ID: "feeds", From: []string{"a@b.com"}})
	require.ErrorIs(t, err, context.Canceled)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "# mine\n", string(data))

	cfg, _ := service.Current()
	require.Empty(t, cfg.Splits)
}

func TestServicePutsANewRuleIntoADottedSection(t *testing.T) {
	service, path := newService(t, "splits.feeds.from = [\"a@b.com\"]\n")

	require.NoError(t, service.PutSplit(context.Background(), config.Split{ID: "news", From: []string{"b@b.com"}}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "splits.feeds.from = [\"a@b.com\"]\n\n[splits.news]\nfrom = [\"b@b.com\"]\n", string(data))
}

const nestedFile = "[spaces.runcoil]\ncolor = \"blue\"\naliases = [\"*@runcoil.com\"]\n\n" +
	"[spaces.dev]\ncolor = \"green\"\naliases = [\"dev@runcoil.com\"]\nparent = \"runcoil\"\n\n" +
	"[spaces.acme]\ncolor = \"red\"\naliases = [\"*@acme.com\"]\n"

func TestPutSpaceNestsOneLevelDeep(t *testing.T) {
	tests := []struct {
		name  string
		space config.Space
		want  string
	}{
		{
			name:  "a space that holds spaces cannot go inside another",
			space: config.Space{ID: "runcoil", Color: "blue", Aliases: []string{"*@runcoil.com"}, Parent: "acme"},
			want:  `space "runcoil": it holds "dev", so it cannot be inside another space`,
		},
		{
			name:  "a space cannot go inside an inner space",
			space: config.Space{ID: "acme", Color: "red", Aliases: []string{"*@acme.com"}, Parent: "dev"},
			want:  `space "acme": space "dev" is inside another space; a space can be inside only a top-level space`,
		},
		{
			name:  "a new space cannot go inside a missing space",
			space: config.Space{ID: "ops", Color: "red", Aliases: []string{"ops@runcoil.com"}, Parent: "gone"},
			want:  `space "ops": there is no space "gone" to be inside`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, path := newService(t, nestedFile)

			err := service.PutSpace(context.Background(), tt.space)
			require.ErrorIs(t, err, config.ErrInvalid)

			invalidErr, ok := errors.AsType[*config.InvalidError](err)
			require.True(t, ok)
			require.Equal(t, tt.want, invalidErr.Message())

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, nestedFile, string(data))
		})
	}
}

func TestPutSpaceInsideATopLevelSpace(t *testing.T) {
	service, path := newService(t, nestedFile)

	require.NoError(t, service.PutSpace(context.Background(), config.Space{ID: "ops", Color: "teal", Aliases: []string{"ops@runcoil.com"}, Parent: "runcoil"}))
	require.NoError(t, service.PutSpace(context.Background(), config.Space{ID: "dev", Color: "green", Aliases: []string{"dev@runcoil.com"}}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, strings.Replace(nestedFile, "parent = \"runcoil\"\n", "", 1)+
		"\n[spaces.ops]\ncolor = \"teal\"\naliases = [\"ops@runcoil.com\"]\nparent = \"runcoil\"\n", string(data))

	cfg, _ := service.Current()
	require.Equal(t, []string{"ops"}, cfg.InnerSpaces("runcoil"))
}

func TestDeleteSpaceWithInnerSpaces(t *testing.T) {
	tests := []struct {
		name        string
		deleteInner bool
		want        string
	}{
		{
			name: "moves inner spaces to the top level",
			want: "[spaces.dev]\ncolor = \"green\"\naliases = [\"dev@runcoil.com\"]\n\n" +
				"[spaces.acme]\ncolor = \"red\"\naliases = [\"*@acme.com\"]\n",
		},
		{
			name:        "deletes inner spaces too",
			deleteInner: true,
			want:        "[spaces.acme]\ncolor = \"red\"\naliases = [\"*@acme.com\"]\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, path := newService(t, nestedFile)

			require.NoError(t, service.DeleteSpace(context.Background(), config.DeleteSpaceParams{ID: "runcoil", DeleteInner: tt.deleteInner}))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tt.want, string(data))

			cfg, problems := service.Current()
			require.Empty(t, problems)
			require.NotContains(t, cfg.Spaces, "runcoil")
			require.Equal(t, !tt.deleteInner, cfg.Spaces["dev"].ID == "dev")
		})
	}
}
