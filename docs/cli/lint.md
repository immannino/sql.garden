# sqlgarden lint

Check a workspace's files for errors.

## Usage

```
sqlgarden lint [folder]
```

## Description

Checks that the workspace can be read and is consistent:

- the file format of `garden.yml`, each canvas and each node file;
- references between nodes, such as a chart's `source`;
- test settings (`assert`, `operator`, `expected`);
- secrets written into `connections.yml`, where only references such as `{ env: … }` are allowed.

Problems are errors or warnings; only errors fail. `lint` reads files only. It needs no data, so it's quick to run on every commit. For a wider check, including secrets in any file, use [`audit`](/cli/audit).

## Examples

```
$ sqlgarden lint
/Users/me/sql.garden/shop: valid (0 warning(s))
```

```sh
sqlgarden lint ~/sql.garden/shop
```

## Exit status

`0` with no errors; `1` with errors; `3` if the workspace can't be read at all.

## See also

[`audit`](/cli/audit) · [`test`](/cli/test) · [Check before you commit](/cli/recipes#check-before-you-commit)
