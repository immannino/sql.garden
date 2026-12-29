# Installation

## macOS

Download `sql.garden-macos-universal.zip` from the [releases page](https://github.com/immannino/sql.garden/releases/latest), unzip it, and move `sql.garden` to your Applications folder.

Or install with [Homebrew](https://brew.sh):

```sh
brew install --cask immannino/tap/sql-garden
```

**Requirements:** macOS 13.0 (Ventura) or later, Apple Silicon or Intel.

The app is notarized by Apple. If macOS warns you on first launch, open **System Settings → Privacy & Security** and click **Open Anyway**.

## Windows

Download `sql.garden.exe` from the [releases page](https://github.com/immannino/sql.garden/releases/latest) and run it. It's a standalone executable with no installer, so you can keep it anywhere.

**Requirements:** Windows 10 or later (64-bit).

## Updating

sql.garden checks for new releases on startup. When an update is available, a banner offers **Install and Restart**. Clicking it downloads the new release, verifies its checksum (and on macOS, checks Apple notarization and the developer signature), saves your canvases, replaces the app, and relaunches. This works for Homebrew cask installs as well. You can also check manually under **Settings → Updates**.

If the app can't overwrite itself (for example, if it's in a read-only directory or still in macOS Downloads), the banner links to the download instead.

## The `sqlgarden` CLI

On macOS, the CLI is bundled with the app. Select **sql.garden → Install Command Line Tool…** to symlink it onto your `PATH`. On Windows and Linux, download it separately from the releases page.

Use `sqlgarden` to create and validate [workspace folders](/guide/workspaces), run workspace tests in CI, open folders in the app, and manage connections or settings from the terminal. Update standalone installs with `sqlgarden upgrade`. See [installing the CLI](/cli/#install).

## Browser sandbox

You can try sql.garden in your browser at [sql.garden/sandbox](https://sql.garden/sandbox) with no install required. It runs DuckDB-Wasm locally in the browser tab. Desktop-only features (the MCP server, database connections, S3 credentials, SQLite/DuckDB file imports, and workspace folders) aren't available in the sandbox.

On a phone, drag the canvas with one finger, pinch to zoom, and move a card by its title bar. The side panels open over the canvas from the icons on the left, and Explore's panes stack.

Your canvases and their tables are kept in that browser, so they're still there after a reload. They don't sync between browsers or devices, and clearing the site's data removes them. A table over 100 MB, or one the browser has no room for, isn't kept, and a message says so. **Settings → Appearance → Clear saved table data** removes the saved tables; a table is saved again when it next changes.

## Building from source

```bash
# Prerequisites: Go 1.26+, Node 22+, Wails v3
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0

git clone https://github.com/immannino/sql.garden
cd sql.garden

# Run in dev mode
wails3 dev

# Build a production app (written to bin/)
wails3 task darwin:package   # macOS
wails3 task windows:build    # Windows
```
