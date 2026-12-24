# sqlgarden lint

Validate workspace files for structural errors.

## Usage

```
sqlgarden lint [folder]
```

## Description

Verifies that a workspace is readable and internally consistent:

- Schema and syntax of `garden.yml`, canvas configs, and node files
- Cross-node references (such as a chart's `source`)
- Test assertion settings (`assert`, `operator`, `expected`)
- No inline secrets in `connections.yml` (only references like `{ env: ... }` are allowed)

Findings are reported as errors or warnings; only errors produce a non-zero exit code. Because `lint` inspects files only and loads no table data, it's fast enough to run on every commit. For a broader scan that also checks for hardcoded secrets in any file, use [`audit`](/cli/audit).

## Examples

```
$ sqlgarden lint
/Users/me/sql.garden/shop: valid (0 warning(s))
```

```sh
sqlgarden lint ~/sql.garden/shop
```

## Exit status

`0` with no errors; `1` if errors are found; `3` if the workspace can't be read.

## See also

[`audit`](/cli/audit) · [`test`](/cli/test) · [Check before you commit](/cli/recipes#check-before-you-commit)
