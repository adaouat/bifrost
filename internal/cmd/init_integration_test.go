//go:build integration

package cmd_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/adaouat/bifrost/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitCmd_CreatesRoots(t *testing.T) {
	ctx := context.Background()
	c := testutil.NewContainer(ctx, t, bifrostBin)

	cfg, err := os.ReadFile("../../testdata/bifrost-deploy-int-test.yml")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, cfg, "/tmp/bifrost.yml", 0o644))

	result, err := c.RunBifrost(ctx,
		"release", "init",
		"--config", "/tmp/bifrost.yml",
		"--env", "test",
		"--app", "app",
	)
	require.NoError(t, err)
	assert.Equal(t, 0, result.ExitCode, "init output:\n%s", result.Output)

	res, err := c.Exec(ctx, []string{"test", "-d", "/var/releases"})
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode, "releases_root should exist after init")

	res, err = c.Exec(ctx, []string{"test", "-d", "/var/shared"})
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode, "shared_root should exist after init")
}

func TestInitCmd_Idempotent(t *testing.T) {
	ctx := context.Background()
	c := testutil.NewContainer(ctx, t, bifrostBin)

	cfg, err := os.ReadFile("../../testdata/bifrost-deploy-int-test.yml")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, cfg, "/tmp/bifrost.yml", 0o644))

	for i := range 2 {
		result, err := c.RunBifrost(ctx,
			"release", "init",
			"--config", "/tmp/bifrost.yml",
			"--env", "test",
			"--app", "app",
		)
		require.NoError(t, err)
		assert.Equal(t, 0, result.ExitCode, "init run %d output:\n%s", i+1, result.Output)
	}
}

func TestInitCmd_CreatesCurrentParent(t *testing.T) {
	ctx := context.Background()
	c := testutil.NewContainer(ctx, t, bifrostBin)

	cfg, err := os.ReadFile("../../testdata/bifrost-current-parent-int-test.yml")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, cfg, "/tmp/bifrost.yml", 0o644))

	result, err := c.RunBifrost(ctx,
		"release", "init",
		"--config", "/tmp/bifrost.yml",
		"--env", "test",
		"--app", "app",
	)
	require.NoError(t, err)
	assert.Equal(t, 0, result.ExitCode, "init output:\n%s", result.Output)

	res, err := c.Exec(ctx, []string{"test", "-d", "/var/www/app"})
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode, "the current symlink's parent should exist after init")

	res, err = c.Exec(ctx, []string{"test", "-e", "/var/www/app/current"})
	require.NoError(t, err)
	assert.NotEqual(t, 0, res.ExitCode, "init must not create current itself")
}

func TestDeployCmd_InitCreatesCurrentParent(t *testing.T) {
	ctx := context.Background()
	c := testutil.NewContainer(ctx, t, bifrostBin)

	cfg, err := os.ReadFile("../../testdata/bifrost-current-parent-int-test.yml")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, cfg, "/tmp/bifrost.yml", 0o644))

	artifact, err := os.ReadFile("../../testdata/release.tar.gz")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, artifact, "/tmp/release.tar.gz", 0o644))

	result, err := c.RunBifrost(ctx,
		"deploy",
		"--config", "/tmp/bifrost.yml",
		"--env", "test",
		"--app", "app",
		"--artifact", "/tmp/release.tar.gz",
		"--release-name", "r1",
		"--init",
	)
	require.NoError(t, err)
	require.Equal(t, 0, result.ExitCode, "deploy output:\n%s", result.Output)

	link, err := c.Exec(ctx, []string{"readlink", "/var/www/app/current"})
	require.NoError(t, err)
	assert.Equal(t, "/srv/releases/r1", strings.TrimSpace(link.Output))
}

func TestDeployCmd_MissingCurrentParentWithoutInit_FailsBeforeRelease(t *testing.T) {
	ctx := context.Background()
	c := testutil.NewContainer(ctx, t, bifrostBin)

	cfg, err := os.ReadFile("../../testdata/bifrost-current-parent-int-test.yml")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, cfg, "/tmp/bifrost.yml", 0o644))

	artifact, err := os.ReadFile("../../testdata/release.tar.gz")
	require.NoError(t, err)
	require.NoError(t, c.CopyFile(ctx, artifact, "/tmp/release.tar.gz", 0o644))

	res, err := c.Exec(ctx, []string{"mkdir", "-p", "/srv/releases", "/srv/shared"})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)

	result, err := c.RunBifrost(ctx,
		"deploy",
		"--config", "/tmp/bifrost.yml",
		"--env", "test",
		"--app", "app",
		"--artifact", "/tmp/release.tar.gz",
		"--release-name", "r1",
	)
	require.NoError(t, err)
	assert.Equal(t, 3, result.ExitCode, "deploy output:\n%s\n%s", result.Output, result.Stderr)
	assert.Contains(t, result.Stderr, "/var/www/app")

	res, err = c.Exec(ctx, []string{"test", "-e", "/srv/releases/r1"})
	require.NoError(t, err)
	assert.NotEqual(t, 0, res.ExitCode, "no release directory may be created when the check fails")
}
