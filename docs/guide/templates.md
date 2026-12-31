# Templates

A template is a shareable canvas folder containing queries, charts, notes, and CSV data. Browse published templates under **File → Open Sample…** in the **Community** tab, open a local folder with **File → Open Template Folder…**, or [open one from a link](#open-from-a-link). Templates are desktop-only and aren't available in the web sandbox.

## Community tab

Open **File → Open Sample…** and switch to **Community** to search published templates by keyword, filter by tag, and open them in a new window. Templates that fetch remote data display their target hosts and aren't openable yet.

## Open from a link

Choose **File → Open from Git URL…** (or **Have a link? Open it…** in the Community tab) and paste:

- the https or SSH address of a repository with `template.json` at its root, or
- a GitHub or GitLab folder address, such as `https://github.com/team/repo/tree/main/sales`, so one repository can hold several templates. The branch or tag name can't contain `/`.

sql.garden fetches it with your own `git`, so private repositories work, and opens it locked like any other template. Nobody has reviewed a template opened this way.

## Sandboxed execution

Because a template runs untrusted SQL, its window launches with **file and network access disabled** for the lifetime of the window. Its queries can only access the template's bundled tables; they can't read or write local files, load extensions, attach databases, or make network requests.

- A top banner identifies the template's author.
- Changes made inside the template window aren't saved and don't affect your other canvases.
- Importing files, fetching URLs, and database connections are disabled.
- Markdown notes can still load external images.

Templates that download remote datasets aren't supported yet.

## Saving a template as a workspace

Click **Save as Workspace Folder…** in the banner or the **File** menu to keep a copy. Because a [workspace folder](/guide/workspaces) runs with full file and network access whenever you open it, sql.garden displays all of the template's SQL for review before saving. Only save templates you trust.

The saved workspace includes your canvas layout as shown in the window along with the template's original tables. Any row mutations executed inside the template window aren't carried over.

## Creating a template

Choose **File → Export as Template…** (desktop only; not available in the web sandbox or inside an open template window) to export the active canvas into a new empty folder:

- Enter a **Title**, **Description**, **Author**, and **License** for `template.json`.
- sql.garden writes `template.json`, `canvas.json`, `README.md`, and one CSV per table and data card (up to the 5 MB total limit). Data cards are exported as ordinary tables.
- A canvas whose [order you arranged](/guide/document-view#card-order) keeps it, listed as card ids in `order` in `canvas.json`.
- The canvas's [documents and dashboards](/guide/document-view#named-views) come along, listing the exported cards. A view with none of its cards exported is left out.
- Explore tabs keep only panes showing exported cards, other than sections, imports and table cards (up to 8 tabs and 24 panes per tab).
- Ingest cards, server-connection settings, and typed query-variable values (other than `-- param:` defaults in SQL) are left out, and the dialog lists everything omitted. Connection strings, file paths, and secrets are never written.
- After writing the folder, sql.garden runs [`sqlgarden template check`](/cli/template) on it and shows any problems.

You can also create or edit a template folder by hand (`template.json`, `canvas.json`, and CSV files) and validate it with [`sqlgarden template check`](/cli/template). To publish a template to the Community tab, open a pull request on [sql.garden-templates](https://github.com/immannino/sql.garden-templates).
