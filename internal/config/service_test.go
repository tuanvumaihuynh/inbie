package config_test

import (
	"context"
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

	err := service.Write(config.AddTable{Section: "spaces", ID: "work", Values: []config.KeyValue{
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

	err := service.Write(config.SetValue{Section: "spaces", ID: "work", Key: "color", Value: "mauve"})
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
				return s.PutSpace("work", config.Space{Color: "green", Symbol: "briefcase", Aliases: []string{"a@x.com"}})
			},
			want: strings.Replace(file, `color = "blue" # team color`, `color = "green" # team color`, 1),
		},
		{
			name: "put an empty field removes its key",
			write: func(s *config.Service) error {
				return s.PutSpace("work", config.Space{Color: "blue", Aliases: []string{"a@x.com"}})
			},
			want: strings.Replace(file, "symbol = \"briefcase\"\n", "", 1),
		},
		{
			name: "put a missing key adds it after the last key",
			write: func(s *config.Service) error {
				return s.PutSpace("side", config.Space{Color: "red", Symbol: "house", Aliases: []string{"b@x.com"}})
			},
			want: strings.Replace(file, "aliases = [\"b@x.com\"]\n", "aliases = [\"b@x.com\"]\nsymbol = \"house\"\n", 1),
		},
		{
			name: "put a new space appends a table without its empty fields",
			write: func(s *config.Service) error {
				return s.PutSpace("home", config.Space{Color: "teal", Aliases: []string{"c@x.com"}})
			},
			want: file + "\n[spaces.home]\ncolor = \"teal\"\naliases = [\"c@x.com\"]\n",
		},
		{
			name: "put a new split",
			write: func(s *config.Service) error {
				return s.PutSplit("feeds", config.Split{From: []string{"*@substack.com"}})
			},
			want: file + "\n[splits.feeds]\nfrom = [\"*@substack.com\"]\n",
		},
		{
			name: "put a grant with otp off removes the key",
			write: func(s *config.Service) error {
				return s.PutGrant("agent", config.Grant{Spaces: []string{"work", "side"}})
			},
			want: strings.Replace(file, "spaces = [\"work\"]\notp = true\n", "spaces = [\"work\", \"side\"]\n", 1),
		},
		{
			name: "put the same values changes nothing",
			write: func(s *config.Service) error {
				return s.PutGrant("agent", config.Grant{Spaces: []string{"work"}, OTP: true})
			},
			want: file,
		},
		{
			name: "delete a space removes its table and comment",
			write: func(s *config.Service) error {
				return s.DeleteSpace("side")
			},
			want: strings.Replace(file, "# Old side project.\n[spaces.side]\ncolor = \"red\"\naliases = [\"b@x.com\"]\n\n", "", 1),
		},
		{
			name: "delete the last table",
			write: func(s *config.Service) error {
				return s.DeleteGrant("agent")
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
		name  string
		data  string
		write func(s *config.Service) error
		want  error
	}{
		{
			name: "put a space with a bad color",
			data: file,
			write: func(s *config.Service) error {
				return s.PutSpace("work", config.Space{Color: "mauve", Aliases: []string{"a@x.com"}})
			},
			want: config.ErrInvalid,
		},
		{
			name: "put a space with a bad ID",
			data: file,
			write: func(s *config.Service) error {
				return s.PutSpace("Work Mail", config.Space{Color: "blue", Aliases: []string{"b@x.com"}})
			},
			want: config.ErrInvalid,
		},
		{
			name: "delete a space a grant uses",
			data: file,
			write: func(s *config.Service) error {
				return s.DeleteSpace("work")
			},
			want: config.ErrInvalid,
		},
		{
			name: "delete a missing split",
			data: file,
			write: func(s *config.Service) error {
				return s.DeleteSplit("feeds")
			},
			want: config.ErrTableNotFound,
		},
		{
			name: "put into a file that does not parse",
			data: "[spaces.work\ncolor = \"blue\"\n",
			write: func(s *config.Service) error {
				return s.PutSplit("feeds", config.Split{From: []string{"a@b.com"}})
			},
			want: config.ErrInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, path := newService(t, tt.data)

			require.ErrorIs(t, tt.write(service), tt.want)

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tt.data, string(data))
		})
	}
}

func TestServiceSubscribe(t *testing.T) {
	service, _ := newService(t, "")

	loads, unsubscribe := service.Subscribe()

	first := <-loads
	require.Empty(t, first.Config.Spaces)

	require.NoError(t, service.PutSplit("feeds", config.Split{From: []string{"a@b.com"}}))

	second := <-loads
	require.Contains(t, second.Config.Splits, "feeds")

	unsubscribe()
	unsubscribe()

	_, ok := <-loads
	require.False(t, ok)

	require.NoError(t, service.DeleteSplit("feeds"))
}

func TestServiceSubscribeKeepsOnlyTheLatestLoad(t *testing.T) {
	service, _ := newService(t, "")

	loads, unsubscribe := service.Subscribe()
	t.Cleanup(unsubscribe)

	require.NoError(t, service.PutSplit("a", config.Split{From: []string{"a@b.com"}}))
	require.NoError(t, service.PutSplit("b", config.Split{From: []string{"b@b.com"}}))

	latest := <-loads
	require.Len(t, latest.Config.Splits, 2)
	require.Empty(t, loads)
}

func TestServiceSubscribeReceivesFileChanges(t *testing.T) {
	service, path := newService(t, "")

	loads, unsubscribe := service.Subscribe()
	t.Cleanup(unsubscribe)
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
	loaded = <-loads
	require.Empty(t, loaded.Problems)
	require.Len(t, loaded.Config.Splits, 1)

	// The watcher sees the service's own write too, but the file has not changed since,
	// so it sends no second load.
	require.NoError(t, service.PutSplit("news", config.Split{From: []string{"b@b.com"}}))
	require.Len(t, (<-loads).Config.Splits, 2)
	require.Never(t, func() bool {
		return len(loads) > 0
	}, 500*time.Millisecond, 50*time.Millisecond)
}
