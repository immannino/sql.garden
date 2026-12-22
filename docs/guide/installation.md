# Installation

## macOS

Download `sql.garden-macos-universal.zip` from the [releases page](https://github.com/immannino/sql.garden/releases/latest), unzip it, and drag sql.garden to your Applications folder.

Or install it with [Homebrew](https://brew.sh):

```sh
brew install --cask immannino/tap/sql-garden
```

**Requirements:** macOS 13.0 (Ventura) or later, Apple Silicon or Intel.

The app is notarized by Apple. If macOS warns you on first launch, open **System Settings → Privacy & Security** and click **Open Anyway**.

## Windows

Download `sql.garden.exe` from the [releases page](https://github.com/immannino/sql.garden/releases/latest) and run it. It's a single program, not an installer: keep it wherever you like.

**Requirements:** Windows 10 or later, 64-bit.

## Updating

sql.garden checks for a new release when it starts. When there is one, a banner offers **Install and Restart**: the app downloads the new version, checks it against the release's checksums (on a Mac, also that Apple has notarized it and that it's signed by the same developer), saves your canvases, replaces itself and reopens. This is also how a copy installed with Homebrew updates. **Settings → Updates** shows the installed and latest versions and does the same.

If the app can't replace itself, for example when it runs from a folder you can't write to, or on a Mac from the Downloads folder before you've moved it to Applications, the banner offers the download instead.

## The `sqlgarden` CLI

On a Mac, the app comes with the command-line tool: choose **sql.garden → Install Command Line Tool…** to put it on your `PATH`. For Windows and Linux it's a separate download. It creates and checks [workspace folders](/guide/workspaces), runs their tests in CI, opens them in the app, and manages the app's connections and settings from a terminal. It updates itself with `sqlgarden upgrade`. See [installing the CLI](/cli/#install).

## Browser sandbox

No installation needed — try the app at [sql.garden/sandbox](https://sql.garden/sandbox). The sandbox runs DuckDB Wasm in your browser. Some features (MCP server, database connections, S3 credentials, SQLite/DuckDB file import, workspace folders) are desktop-only.

## Building from source

```bash
# Prerequisites: Go 1.26+, Node 22+, Wails v3
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0

git clone https://github.com/immannino/sql.garden
cd sql.garden

# Run in dev mode
wails3 dev

# Build a production app (written to bin/)
wails3 task darwin:package   # macOS
wails3 task windows:build    # Windows
```
