# sqlgarden open

Open a workspace folder in the sql.garden desktop app.

## Usage

```
sqlgarden open [options] [folder]
```

## Description

Opens the specified workspace (default: current workspace) in the desktop app, launching the app if it isn't running. If a window already has that workspace open, it's brought to the front; otherwise a new window opens.

How the CLI locates the desktop app:

- **macOS:** Uses the app bundle it was installed from (via **Install Command Line Tool…**), or falls back to the system-registered `sql.garden` installation.
- **Windows:** Looks for `sql.garden.exe` next to `sqlgarden.exe`, on `PATH`, or in `%LOCALAPPDATA%\Programs\sql.garden`.

Pass `--app` or set `SQLGARDEN_APP` to target a specific binary. The desktop app runs on macOS and Windows.

## Options

| Option | Description |
|---|---|
| `--app <path>` | Path to the desktop app (`.app` bundle on macOS, executable elsewhere). Also `SQLGARDEN_APP` |

## Examples

```sh
cd ~/sql.garden/ops
sqlgarden open
```

```sh
sqlgarden open ~/sql.garden/sales
```

Open with a specific build:

```sh
SQLGARDEN_APP=~/Downloads/sql.garden.app sqlgarden open
```

## Exit status

`0` when the workspace opens in the app. `1` if the app failed to launch (on macOS, also when sql.garden isn't installed). `2` if the folder isn't a workspace (create one with [`init`](/cli/init)) or if the desktop binary can't be found on Windows/Linux.

## See also

[`init`](/cli/init) · [Workspace folders](/guide/workspaces)
