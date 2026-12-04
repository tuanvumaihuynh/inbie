package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/tuanvumaihuynh/inbie/internal/config"
)

type configOptions struct {
	configPath string
	check      bool
}

func newConfigCommand() *cobra.Command {
	var opts configOptions

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show the config file and the rules in force",
		Long:  "Show the config file and the rules in force. With --check, only report the file's problems, and exit with 1 when any is an error.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConfig(cmd, opts)
		},
	}

	cmd.Flags().StringVar(&opts.configPath, "config", "", "path of the config file (default ~/.config/inbie/config.toml)")
	cmd.Flags().BoolVar(&opts.check, "check", false, "only report problems")

	return cmd
}

func runConfig(cmd *cobra.Command, opts configOptions) error {
	path, err := resolveConfigPath(opts.configPath)
	if err != nil {
		return err
	}

	data, err := config.ReadFile(path)
	if err != nil {
		return err
	}

	cfg, problems := config.Load(data)
	out := cmd.OutOrStdout()

	if !opts.check {
		fmt.Fprintf(out, "file:   %s\n", path)
		fmt.Fprintf(out, "spaces: %s\n", list(cfg.Spaces))
		fmt.Fprintf(out, "splits: %s\n", list(cfg.Splits))
		fmt.Fprintf(out, "grants: %s\n", list(cfg.Grants))
	}

	for _, p := range problems {
		if p.Line == 0 {
			fmt.Fprintf(out, "%s: %s\n", path, p)
			continue
		}

		fmt.Fprintf(out, "%s:%s\n", path, p)
	}

	if opts.check && len(problems) == 0 {
		fmt.Fprintln(out, "no problems")
	}

	if config.HasError(problems) {
		return errors.New("the config has errors")
	}

	return nil
}

func list[V any](m map[string]V) string {
	if len(m) == 0 {
		return "none"
	}

	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	return strings.Join(ids, ", ")
}
