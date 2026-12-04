package config_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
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
