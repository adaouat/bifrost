# Spec 02 — Configuration

## File location

Bifrost resolves the config file path using the following priority chain (first match wins):

| Priority | Source | Notes |
|---|---|---|
| 1 | `--config <path>` CLI flag | Always wins when set |
| 2 | `BIFROST_FILE` environment variable | Useful in CI/CD; whitespace-only is treated as unset |
| 3 | `.config/bifrost.yml` | Used if the file exists on disk |
| 4 | `.bifrost.yml` | Default fallback |

If the resolved file does not exist, loading fails with an error.

### `config init` write destination

The `config init` command applies the same priority chain for the output path, except
step 3 checks whether the `.config/` **directory** exists (not the file, since the file is
being created). See [ADR-0008](../adr/0008-config-path-resolution.md) for rationale.

## Hierarchy and merge rules

Configuration is defined at three levels merged from lowest to highest priority:

```
Global (root of YAML) < Environment < Application
```

| Type | Merge behavior |
|---|---|
| Maps / objects | Deep merge — all keys kept, child value wins on conflict |
| Lists (hooks) | Concatenated across all levels, then sorted by `priority` ascending |
| Scalars | Child overrides parent |

After merging, `paths.releases_root` and `paths.shared_root` are required. If either
is missing the command fails with exit code 2 and a specific error message.

`paths.current` is optional. When set, it must not equal `releases_root` and must not be
`shared_root` or a path inside it (exit code 2). Its parent directory is checked alongside
the roots before any release work, and created by `deploy --init` and `release init`.

## Full schema

```yaml
# ── Strategy ───────────────────────────────────────────────────────────────────
strategy: atomic                 # Deployment strategy. Default: atomic. See ADR-0006.
                                 # v0 valid values: atomic
                                 # v4/v5: docker, k8s

# ── Servers (v1) ───────────────────────────────────────────────────────────────
# Named SSH target servers. Referenced by name from environments / applications.
# If no servers are referenced, Bifrost runs in local mode (v0 behaviour).
servers:
  <server_name>:
    host: 192.168.1.10           # REQUIRED. Hostname or IP address.
    port: 22                     # Default: 22
    user: deploy                 # REQUIRED. SSH username.
    key_file: ~/.ssh/id_rsa      # Optional. Private key path. ~ is expanded.
                                 # Falls back to SSH agent (SSH_AUTH_SOCK) if omitted.
    staging_dir: /tmp            # Optional. Base dir for the remote staging folder.
                                 # Full path: {staging_dir}/bifrost-{uuid}/

# ── Global defaults ────────────────────────────────────────────────────────────
paths:
  releases_root: /var/www/releases  # REQUIRED after merge
  shared_root: /var/www/shared      # REQUIRED after merge
  current: /var/www/current         # Optional. Path of the `current` symlink.
                                    # Default: {releases_root}/current
  shared:
    directories: []                 # Relative paths symlinked into each release
    files: []                       # Relative paths symlinked into each release

settings:
  releases_to_keep: 10             # Number of old releases to retain (default: 10)

variables:                         # String key-value pairs available in hook templates
  key: value                       # Values must be strings (quote non-string YAML scalars)

hooks:
  pre_extract: []    # Runs before artifact extraction
  post_extract: []   # Runs after extraction, before pre_link — raw release dir available
  pre_link: []       # Runs before shared resource linking
  post_link: []      # Runs after shared resource linking
  pre_activate: []   # Runs before current symlink is updated
  post_activate: []  # Runs after current symlink is updated
  pre_purge: []      # Runs before old-release purge
  post_purge: []     # Runs after old-release purge

# ── Environments ───────────────────────────────────────────────────────────────
environments:
  <env_name>:
    name: "Human-readable name"    # Optional
    servers: [<server_name>, ...]  # Optional (v1). Default for all apps in this env.
    applications:                  # REQUIRED — at least one application
      <app_name>:
        name: "Human-readable name"
        servers: [<server_name>]   # Optional (v1). Overrides env-level servers list.
        paths: { ... }             # Override / extend global + env paths
        settings: { ... }
        variables: { ... }
        hooks: { ... }
    paths: { ... }
    settings: { ... }
    variables: { ... }
    hooks: { ... }
```

A top-level `servers:` block only has effect when referenced from an `environments:` block
(directly or via an application's `servers:` override) — that reference is what actually
puts a deployment in client mode. A config with `servers:` but no `environments:` key is a
**flat config** (see [ADR-0009](../adr/0009-self-agent-model.md)): flat configs are always
agent mode and never open an SSH connection, so a declared `servers:` block would silently
have no effect. `Load` rejects this combination at load time (exit 2) rather than deploying
locally with no warning.

## Hook entry schema

```yaml
cmd: "systemctl restart nginx"   # REQUIRED. Supports Go text/template syntax.
priority: 99999                  # Execution order, ascending. Default: 99999.
sudo: false                      # Wrap command in: sudo sh -c "<cmd>"
cmd_dir: ~                       # Working directory. Default: release directory.
allow_fail: false                # Continue deployment on non-zero exit code.
interactive: false               # Prompt user for confirmation before running.
```

## Hook lifecycle

The `deploy` pipeline fires all 8 hooks, in this order:

```
pre_extract → [extract]      → post_extract
pre_link    → [link shared]  → post_link
pre_activate → [switch current] → post_activate
pre_purge   → [purge]        → post_purge
```

| List | When it runs |
|---|---|
| `pre_extract` | Before artifact extraction |
| `post_extract` | After artifact extraction, before `pre_link` — raw release dir available |
| `pre_link` | After `post_extract`, before shared resource linking |
| `post_link` | After shared resource linking |
| `pre_activate` | After `post_link`, before `current` symlink update |
| `post_activate` | After `current` symlink update |
| `pre_purge` | Before old-release purge |
| `post_purge` | After old-release purge |

`release activate` and `release rollback` only fire `pre_activate` / `post_activate`,
around their existing `current` symlink update — they don't extract or purge, so the
other six hooks don't apply to those commands.

## Example config

```yaml
paths:
  releases_root: /var/www/webroot/ROOT
  shared_root: /var/nas/shared

settings:
  releases_to_keep: 30

variables:
  app_env: production

environments:
  prod:
    name: Production
    applications:
      web:
        name: Web Application
        paths:
          shared:
            directories:
              - var/log
              - var/cache
            files:
              - .env
              - config/secrets.yml
        hooks:
          post_extract:
            - cmd: "composer install --no-dev --optimize-autoloader"
              cmd_dir: "{{ .Directories.Working }}"
          post_activate:
            - cmd: "systemctl reload php-fpm"
              sudo: true
              priority: 10
            - cmd: "systemctl reload nginx"
              sudo: true
              priority: 20
```
