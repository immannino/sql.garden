# sqlgarden info

Summarize a workspace.

## Usage

```
sqlgarden info [options] [folder]
```

## Description

Prints the workspace's name and folder, each canvas with how many nodes of each kind it has, the tables in `data/` with their sizes, and the connections listed in `connections.yml`.

## Options

| Option | Description |
|---|---|
| `--json` | Print as JSON |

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

[`run`](/cli/run) · [Workspace folders](/guide/workspaces)
