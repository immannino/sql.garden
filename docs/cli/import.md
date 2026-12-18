# sqlgarden import

Copy the desktop app's saved canvases into a workspace.

## Usage

```
sqlgarden import [options] <state.db> [folder]
```

## Description

Copies the canvases and table data the desktop app keeps in its own database (`state.db`) into a workspace folder (default: the current one). The database is only read.

The saved connections the queries use are listed in [`connections.yml`](/guide/workspaces#connections-yml), without secrets. A connection string kept in the credential store isn't read; its entry says `dsn: { keychain: sql.garden/connection:<id> }`.

`state.db` is in the app's data folder:

| System | Path |
|---|---|
| macOS | `~/Library/Application Support/sql.garden/state.db` |
| Windows | `%AppData%\sql.garden\state.db` |
| Linux | `~/.config/sql.garden/state.db` |

In the app, **File → Save as Workspace Folder** does the same for the canvases you have open.

## Options

| Option | Description | Default |
|---|---|---|
| `--name <name>` | Workspace name | the folder name |
| `--force` | Write into a folder that's already a workspace | |

## Examples

```sh
sqlgarden import "$HOME/Library/Application Support/sql.garden/state.db" ~/sql.garden/Default
sqlgarden open ~/sql.garden/Default
```

## Exit status

`0` on success; `2` if the folder is already a workspace and `--force` isn't given.

## See also

[`open`](/cli/open) · [Workspace folders](/guide/workspaces)
