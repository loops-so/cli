# Loops CLI

Manage your [Loops](https://loops.so) account from the terminal — send transactional emails, manage contacts, events, mailing lists, and more.

> [!NOTE]
> This is beta software. While we're cooking up our first official release there may be breaking changes and other bugs.

## Usage

```
loops [command] [flags]
```

Run `loops --help` to see available commands, or `loops [command] --help` for details on a specific command.

See [the docs](https://loops.so/docs/cli) for comprehensive usage.

## Installation

### Homebrew

```
brew install loops-so/tap/loops
```

### Script for macOS, Linux, Windows via WSL

```bash
curl -fsSL https://install.loops.so/cli | sh
```

To install a specific version or to a custom path, append `-s -- <version> <path>` to `sh` in the command above. The default installation path is `~/.local/bin`.

### Script for Windows PowerShell

```
irm https://raw.githubusercontent.com/Loops-so/cli/main/install.ps1 | iex
```

### Go install

```bash
go install github.com/loops-so/cli/cmd/loops@latest
```

## Auth

The CLI requires a Loops API key. Get one from [Settings > API](https://app.loops.so/settings?page=api).

### Keyring storage

Store a key with `loops auth login <name>`. Run this again with a different name to store keys for multiple teams.

In a script, pipe the key in with `--key-stdin`:

```bash
printf '%s' "$KEY" | loops auth login my-team --key-stdin
```

- `loops auth use <name>` — set a stored key as the default
- `loops auth list` — list stored keys and see which is the default

Use `--team <name>` on any command to pick a specific stored key.

### Precedence

When multiple keys are available, the CLI resolves them in this order:

1. `LOOPS_API_KEY` env var
1. `--team` flag
1. The current default (set via `loops auth use`)
1. The only stored key, when exactly one exists

## Environment variables

| Variable | Description |
| --- | --- |
| `LOOPS_API_KEY` | API key to use directly — useful for CI or when keyring storage isn't available. |
| `LOOPS_ENDPOINT_URL` | API base URL override, including `/api/v1`. Takes precedence over configured team endpoints. |
| `NO_COLOR` | Set to `1` to disable color output. `0` or unset leaves color on. |

## Endpoint overrides

To save a different API host for a named team, set `LOOPS_ENDPOINT_URL` when logging in:

```sh
LOOPS_ENDPOINT_URL=https://app.l3s.email/api/v1 loops auth login staging-primary
```

Login saves a nondefault endpoint in the optional `endpointOverrides` map in `config.yml` and reports it in the confirmation. Leaving the variable unset preserves an existing override; explicitly setting it to `https://app.loops.so/api/v1` removes that team's override. This also applies to `--skip-verify`. URL comparisons ignore surrounding whitespace, trailing slashes, and scheme/hostname case, while preserving path case.

You can also edit the map directly. On macOS, the config directory is `~/Library/Application Support/loops`; `LOOPS_CONFIG_DIR` overrides the directory.

```yaml
activeTeam: staging
teams:
  - production
  - staging
endpointOverrides:
  staging: https://staging.example.com/api/v1
```

The selected team (`--team`, the active team, or the only stored team) determines the endpoint override. Login uses the name being saved. `LOOPS_ENDPOINT_URL` takes precedence; teams without an override use `https://app.loops.so/api/v1`. When `LOOPS_API_KEY` is set, saved config is ignored entirely: the endpoint comes from `LOOPS_ENDPOINT_URL` or the default. The map is omitted by default.

`loops auth list` shows an endpoint URL column when a stored team has an override; JSON entries include `endpointUrl` only for teams with overrides. `loops auth logout <name>` removes that team's stored key and endpoint override.
