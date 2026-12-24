# sqlgarden import

Export the desktop app's local canvases into a workspace folder.

## Usage

```
sqlgarden import [options] <state.db> [folder]
```

## Description

Copies canvases and table data from the desktop app's local database (`state.db`) into a workspace folder (default: current directory). `state.db` is opened read-only and never modified.

Connections referenced by queries are written to [`connections.yml`](/guide/workspaces#connections-yml) without secrets. Connection strings stored in the OS credential store aren't read; they are recorded as `dsn: { keychain: sql.garden/connection:<id> }`.

Default `state.db` locations:

| Platform | Path |
|---|---|
| macOS | `~/Library/Application Support/sql.garden/state.db` |
| Windows | `%AppData%\sql.garden\state.db` |
| Linux | `~/.config/sql.garden/state.db` |

Inside the desktop app, **File → Save as Workspace Folder…** performs the same export for the active window.

## Options

| Option | Description | Default |
|---|---|---|
| `--name <name>` | Workspace name | Folder name |
| `--force` | Overwrite an existing workspace in the target folder | |

## Examples

```sh
sqlgarden import "$HOME/Library/Application Support/sql.garden/state.db" ~/sql.garden/Default
sqlgarden open ~/sql.garden/Default
```

## Exit status

`0` on success; `2` if the target folder is already a workspace and `--force` wasn't passed.

## See also

[`open`](/cli/open) · [Workspace folders](/guide/workspaces)
