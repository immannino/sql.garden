# sqlgarden config

Read and change the desktop app's settings.

## Usage

```
sqlgarden config list [--json]
sqlgarden config get   <setting>
sqlgarden config set   <setting> <value>
sqlgarden config set   <secret setting> [--from-env <variable> | --stdin]
sqlgarden config unset <setting>
```

## Description

`theme` and `s3.*` are the settings from the app's Settings window; `ai.*` configures the app's backend AI settings in `state.db`. If the app is open, it applies a change within a second.

### Settings

| Setting | Value |
|---|---|
| `theme` | `system`, `light` or `dark` |
| `ai.enabled` | `true` or `false` |
| `ai.provider` | `anthropic` or `openai` |
| `ai.model` | The model name |
| `ai.api_key` | Secret: the provider's API key |
| `ai.prompt` | Extra instructions for the assistant |
| `s3.key_id` | Secret: the default S3 access key id |
| `s3.secret` | Secret: the default S3 secret access key |
| `s3.region` | Default S3 region |
| `s3.endpoint` | Default S3-compatible endpoint (blank for AWS) |

### Secrets

Secret settings go to your [credential store](/guide/connections#where-secrets-are-stored). You give them with `--from-env`, `--stdin` or at the prompt, never as an argument. They're never printed: `get` and `list` show `(set)` or `(not set)`.

## Subcommands

| Subcommand | Description |
|---|---|
| `list` | Show every setting (`--json` for JSON) |
| `get <setting>` | Print one setting |
| `set <setting> [value]` | Change a setting. For a secret, use `--from-env <variable>` or `--stdin`, or type it at the prompt |
| `unset <setting>` | Put a setting back to its default; for a secret, remove it from the credential store |

## Options

| Option | Description |
|---|---|
| `--app-dir <folder>` | The app's data folder. Also `SQLGARDEN_APP_DIR` |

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

`0` on success; `2` for an unknown setting, a value that isn't allowed, or a secret given as an argument.

## See also

[`connection`](/cli/connection) · [Set up a new machine](/cli/recipes#set-up-a-new-machine)
