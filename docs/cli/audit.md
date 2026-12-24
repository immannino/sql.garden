# sqlgarden audit

Scan a workspace for hardcoded secrets, unset environment variables, and data issues.

## Usage

```
sqlgarden audit [options] [folder]
```

## Description

Runs all [`lint`](/cli/lint) checks, plus the following checks:

| Finding | Level |
|---|---|
| Likely secrets in any shared file (AWS access keys, private keys, API tokens, URLs with embedded passwords) | error |
| Possible secret assignments (such as `password = "..."`) | warning |
| Environment variables referenced in `connections.yml` that aren't set in the current shell | warning |
| Table nodes whose backing file in `data/` is missing | warning |
| Files in `data/` over 50 MB that aren't gitignored | warning |
| Missing `.garden/` entry in `.gitignore` | warning |

Skips `.garden/`, `data/`, `.git/`, and files larger than 1 MB.

## Options

| Option | Description |
|---|---|
| `--json` | Output findings as JSON |

## Examples

```
$ sqlgarden audit
ERROR   connections.yml: connection Warehouse: dsn must be a reference like { keychain: ... } or { env: ... }, never a value
ERROR   connections.yml: contains what looks like a URL with a password in it; keep secrets out of the folder
WARNING connections.yml: $ANALYTICS_URL isn't set in this shell (an environment in the app can set it: sqlgarden env)
2 error(s), 1 warning(s)
```

```sh
sqlgarden audit --json | jq '.findings[] | select(.level == "error")'
```

## Exit status

`0` with no errors (warnings still exit `0`); `1` if errors are found; `3` if the workspace can't be read.

## See also

[`lint`](/cli/lint) · [Where secrets are stored](/guide/connections#where-secrets-are-stored) · [Check before you commit](/cli/recipes#check-before-you-commit)
