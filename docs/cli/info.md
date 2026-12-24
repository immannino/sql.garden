# sqlgarden info

Print a summary of a workspace.

## Usage

```
sqlgarden info [options] [folder]
```

## Description

Displays the workspace name and path, each canvas with its node counts by type, saved tables in `data/` with file sizes, and connections listed in `connections.yml`.

## Options

| Option | Description |
|---|---|
| `--json` | Output as JSON |

## Examples

```
$ sqlgarden info
shop
/Users/me/sql.garden/shop

Canvases
  Main                 1 chart, 1 note, 1 query, 1 test

Tables (data/)
  orders               10.9 KB

Connections (connections.yml)
  none
```

```sh
sqlgarden info --json | jq '.tables[].name'
```

## See also

[`ls`](/cli/ls) · [`run`](/cli/run) · [Workspace folders](/guide/workspaces)
