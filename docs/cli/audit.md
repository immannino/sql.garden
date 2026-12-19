# sqlgarden audit

Look for secrets, unset variables and data problems in a workspace.

## Usage

```
sqlgarden audit [options] [folder]
```

## Description

Runs every [`lint`](/cli/lint) check, then looks for:

| Finding | Level |
|---|---|
| Text that looks like a secret in any shared file: AWS access keys, private keys, API tokens, URLs with a password in them | error |
| Text that may be a secret, such as `password = "…"` | warning |
| Variables `connections.yml` refers to that aren't set in the shell you run it from | warning |
| Table nodes whose `data/` file is missing | warning |
| `data/` files over 50 MB that git would commit | warning |
| A `.gitignore` that doesn't leave out `.garden/` (the local cache) | warning |

It skips `.garden/`, `data/` and `.git/`, and files over 1 MB.

## Options

| Option | Description |
|---|---|
| `--json` | Print the findings as JSON |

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

`0` with no errors (warnings are fine); `1` with errors; `3` if the workspace can't be read.

## See also

[`lint`](/cli/lint) · [Where secrets are stored](/guide/connections#where-secrets-are-stored) · [Check before you commit](/cli/recipes#check-before-you-commit)
