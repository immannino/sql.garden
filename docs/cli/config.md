# sqlgarden config

Read and update desktop app settings.

## Usage

```
sqlgarden config list [--json]
sqlgarden config get   <setting>
sqlgarden config set   <setting> [<value> | --from-env <variable> | --stdin]
sqlgarden config set   <secret setting> [--from-env <variable> | --stdin]
sqlgarden config unset <setting>
```

## Description

`theme` and `s3.*` match the desktop app's **Settings** window; `ai.*` configures backend AI settings in `state.db`. If the desktop app is open, changes apply within a second.

### Settings

| Setting | Value |
|---|---|
| `theme` | `system`, `light`, or `dark` |
| `ai.enabled` | `true` or `false` |
| `ai.provider` | `anthropic` or `openai` |
| `ai.model` | Model name |
| `ai.api_key` | Secret: provider API key |
| `ai.prompt` | Additional system instructions for the assistant |
| `s3.key_id` | Secret: default S3 access key ID |
| `s3.secret` | Secret: default S3 secret access key |
| `s3.region` | Default S3 region |
| `s3.endpoint` | Default S3-compatible endpoint (leave blank for AWS S3) |

### Secrets

Secret settings are stored in your OS [credential store](/guide/connections#where-secrets-are-stored). Pass them using `--from-env`, `--stdin`, or an interactive prompt rather than a command-line argument. Secret values are never printed: `get` and `list` display `(set)` or `(not set)`.

## Subcommands

| Subcommand | Description |
|---|---|
| `list` | List all settings (`--json` for JSON output) |
| `get <setting>` | Print a single setting |
| `set <setting> [value]` | Update a setting (for secrets, pass `--from-env <variable>`, `--stdin`, or enter at the prompt) |
| `unset <setting>` | Reset a setting to its default (for secrets, deletes it from the credential store) |

## Options

| Option | Description |
|---|---|
| `--app-dir <folder>` | Override the app's data directory (also `SQLGARDEN_APP_DIR`) |

## Examples

```
$ sqlgarden config list
ai.api_key   (not set)
ai.enabled   false
ai.model     claude-sonnet-4-6
ai.prompt
ai.provider  anthropic
s3.endpoint
s3.key_id    (not set)
s3.region
s3.secret    (not set)
theme        system
```

```sh
sqlgarden config set theme dark
sqlgarden config set ai.enabled true
sqlgarden config set ai.api_key --from-env ANTHROPIC_API_KEY
sqlgarden config get ai.api_key        # (set)
sqlgarden config unset ai.api_key
```

## Exit status

`0` on success; `1` if a change couldn't be saved or a stored secret can't be read; `3` if the app's settings can't be opened; `2` for an unknown setting, invalid value, or a secret passed directly as an argument.

## See also

[`connection`](/cli/connection) · [Set up a new machine](/cli/recipes#set-up-a-new-machine)
