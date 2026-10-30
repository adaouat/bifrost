package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/adaouat/bifrost/internal/cmd/cmdutil"
	"github.com/spf13/cobra"
)

const scaffold = `# yaml-language-server: $schema=https://raw.githubusercontent.com/adaouat/bifrost/main/bifrost.schema.json
# bifrost configuration
# Reference: https://github.com/adaouat/bifrost/blob/main/docs/specs/02-configuration.md

# ── Strategy ───────────────────────────────────────────────────────────────────
strategy: atomic # v0 valid values: atomic

# ── Global defaults ────────────────────────────────────────────────────────────
paths:
  releases_root: /var/www/releases # REQUIRED after merge
  shared_root: /var/www/shared # REQUIRED after merge
  # current: /var/www/current # Optional. Path of the current symlink (default: {releases_root}/current)
  shared:
    directories: [] # Relative paths symlinked into each release
    files: [] # Relative paths symlinked into each release

settings:
  releases_to_keep: 10 # Number of old releases to retain

variables: {} # String key-value pairs for hook templates: {{ .Variables.key }}

hooks:
  pre_extract: [] # Before artifact extraction
  post_extract: [] # After extraction, before shared linking
  pre_link: [] # Before shared resource linking
  post_link: [] # After shared resource linking
  pre_activate: [] # Before current symlink update
  post_activate: [] # After current symlink update
  pre_purge: [] # Before old-release purge
  post_purge: [] # After old-release purge

# ── Environments ───────────────────────────────────────────────────────────────
environments:
  production:
    name: "Production"
    applications:
      web:
        name: "Web Application"
        paths:
          shared:
            directories:
              - var/log
              - var/cache
            files:
              - .env
        hooks:
          post_activate:
            - cmd: "systemctl reload php-fpm"
              sudo: true
              priority: 10
`

var initWrite = func(path string, data []byte, perm uint32) error {
	return os.WriteFile(path, data, fs.FileMode(perm))
}

// SetInitWrite replaces the write function used by config init (for testing).
// Pass nil to restore the default.
// Tests that call this must not run in parallel — this is a package-level global.
func SetInitWrite(fn func(string, []byte, uint32) error) {
	if fn == nil {
		initWrite = func(path string, data []byte, perm uint32) error {
			return os.WriteFile(path, data, fs.FileMode(perm))
		}
	} else {
		initWrite = fn
	}
}

func newInitCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Scaffold a default .bifrost.yml configuration file",
		RunE: func(cmd *cobra.Command, _ []string) error {
			path := initPath(cmd)

			if !force {
				if _, err := cmdutil.StatFile(path); err == nil {
					return fmt.Errorf("%s already exists — use --force to overwrite", path)
				} else if !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("checking %s: %w", path, err)
				}
			}

			if err := initWrite(path, []byte(scaffold), 0o644); err != nil {
				return fmt.Errorf("writing %s: %w", path, err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "created %s\n", path)
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing file")

	return cmd
}

// initPath returns the output path for config init.
// Priority: --config flag → BIFROST_FILE env var → InitDest (checks .config/ dir)
func initPath(cmd *cobra.Command) string {
	explicit, _ := cmd.Root().PersistentFlags().GetString("config")
	if explicit != "" {
		return explicit
	}
	return cmdutil.ResolveInitDest()
}
