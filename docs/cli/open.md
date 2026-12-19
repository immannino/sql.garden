# sqlgarden open

Open a workspace in the sql.garden desktop app.

## Usage

```
sqlgarden open [options] [folder]
```

## Description

Opens the workspace (by default, the one you're in) in the desktop app, starting the app if it isn't running. If a window already shows the workspace, that window comes to the front; otherwise the workspace opens in a new window.

The CLI finds the app the way your system opens it:

- **macOS:** the app it came with, if you installed it with **Install Command Line Tool…**; otherwise wherever sql.garden is installed.
- **Windows:** `sql.garden.exe` next to `sqlgarden.exe`, on your `PATH`, or in `%LOCALAPPDATA%\Programs\sql.garden`.

To use a particular copy, pass `--app` or set `SQLGARDEN_APP`. The desktop app runs on macOS and Windows.

## Options

| Option | Description |
|---|---|
| `--app <path>` | The app to open it with: an `.app` on macOS, the program elsewhere. Also `SQLGARDEN_APP` |

## Examples

```sh
cd ~/sql.garden/ops
sqlgarden open
```

```sh
sqlgarden open ~/sql.garden/sales
```

Open it with a build you're testing:

```sh
SQLGARDEN_APP=~/Downloads/sql.garden.app sqlgarden open
```

## Exit status

`0` once the app has the workspace. `1` if the system couldn't start the app (on macOS, also when sql.garden isn't installed). `2` if the folder isn't a workspace (create one with [`init`](/cli/init)), or, on Windows and Linux, if the app can't be found.

## See also

[`init`](/cli/init) · [Workspace folders](/guide/workspaces)
