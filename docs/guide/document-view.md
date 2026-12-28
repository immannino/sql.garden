# Document view

Document view displays any canvas as a runnable vertical log — notes, SQL queries with variables and results, charts, and tests in reading order — using the same underlying cards and workspace files. It works in both the desktop app and the web sandbox.

## Switching views

Switch any canvas tab between **Canvas** and **Document** using:

- The **Canvas / Document** toggle in the top toolbar
- **View → Document View** (**⇧⌘D** on macOS, **Ctrl+Shift+D** on Windows and Linux)
- The **Canvas** button at the top right of Document view

Which view a canvas is in is kept locally on this machine per workspace and isn't written to workspace files. Switching views never duplicates or changes your cards.

## Card order

Cards appear in the same reading order used by [HTML report export](/guide/menus-shortcuts#toolbars): [sections](/guide/nodes#section) become headings with their members ordered top to bottom, left to right, and loose cards appear around them in reading order. Cards with matching coordinates follow the canvas's `order` list in `canvas.yml`.

Cards appended from Document view (**+ Note**, **+ Query**, **+ Chart**, **+ Section**) or from **Add to log** in [Explore](/guide/explore) are placed below all existing cards so they always land at the end of both Document view and `canvas.yml`.

## Editing and running in place

- **Notes:** Double-click a note (or click **Edit**) to edit its Markdown in place; press **Esc** or **Done** to return to rendered prose.
- **Queries:** Edit SQL inline, set [query variables](/guide/variables), choose a connection (desktop), and press **Run** (**⌘↵** / **Ctrl+Enter**). Results render in the same sortable, filterable, copyable [results table](/guide/nodes#results-table) used on the canvas and in Explore. Click **+ Chart** on a query block to append a chart linked to it.
- **Charts:** Render from their linked query or inline SQL. Click **Edit chart** to open the properties panel or **Preview** to edit full-screen, and **Run** to refresh their data.
- **Tests:** Show their pass/fail badge and assertion summary, with collapsible SQL and a **Run** button.

## Nothing runs on open

Opening a workspace or switching to a canvas in Document view never runs queries or charts automatically.

Press **Run all in order** (or **⇧⌘R** / **Ctrl+Shift+R**) to run every read-only query, inline chart, data-linked chart, and test sequentially from top to bottom. Each card runs through the exact same path as its own **Run** button — honoring [workspace trust review](/guide/workspaces), [template locking](/guide/templates), [query variable binding](/guide/variables), and read-only Postgres server transactions. Queries that write data are skipped and flagged so you can run them explicitly with their own **Run** button.

## Logging from Explore

In an [Explore](/guide/explore) query pane, click **Add to log** to append the query (along with its target connection and typed variable values) as a new query card at the end of the active canvas and switch to Document view. Use this during ad-hoc exploration or incident triage to promote scratchpad queries into a readable, rerunnable log.

## Exporting

Use **File → Export Report…** (**⌘E** / **Ctrl+E**) or **File → Export as Markdown…** to save the log as a self-contained HTML page (printable to PDF) or Markdown document.
