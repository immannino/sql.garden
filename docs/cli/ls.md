# sqlgarden ls

List a workspace's cards.

## Usage

```
sqlgarden ls [options] [folder]
```

## Description

Prints one line for each card, and for each [query file](/guide/queries) without one: its canvas folder, kind, name, id, [query variables](/guide/variables) and connection. Use it to find what to pass to [`run`](/cli/run), which takes a query's name or id. `sqlgarden list` is the same command.

## Options

| Option | Description |
|---|---|
| `--canvas <folder>` | Only the cards on this canvas |
| `--kind <kind>`, `-k` | Only cards of this kind, such as `query`, `chart` or `test` |
| `--views` | List the canvases' [named views](/guide/document-view#named-views) instead: canvas, kind, name, id and number of cards |
| `--json` | Output as JSON, including each variable's type and default |

## Exit status

| Code | Meaning |
|---|---|
| `0` | Listed, even when there are no cards |
| `2` | Wrong usage, such as an unknown canvas |
| `3` | The workspace couldn't be read |

## Examples

```
$ sqlgarden ls
CANVAS  KIND      NAME                 ID          VARIABLES  CONNECTION
main    markdown  Start here           n_23c7588a
main    query     Revenue by region    q_f6d473bc
main    chart     Revenue by region    c_5df3ed72
main    test      No negative amounts  t_23127b74
```

```sh
sqlgarden ls --views
```

```sh
sqlgarden ls --kind query --json | jq -r '.[].name'
```

## See also

[`info`](/cli/info) · [`run`](/cli/run)
