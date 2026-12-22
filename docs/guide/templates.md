# Templates

A template is a ready-made canvas in a folder: its queries, charts, notes and data. Open published templates from **File → Open Sample…** in the **Community** tab, or open a local folder with **File → Open Template Folder…**. Templates are a desktop app feature and aren't available in the web sandbox.

## Community tab

Open **File → Open Sample…** and switch to **Community** to browse published templates. You can search by text, filter by tag, and open a template in a new window. Templates that require downloading data from the web are listed with the hosts they use and can't be opened yet.

## Opening someone else's template

A template is someone else's SQL, so its window runs with **file and network access off**. Its queries work on the template's own tables, and can't read or write your files, load extensions, attach databases or fetch from the web. That stays so for as long as the window is open.

- The banner names the template's author.
- Nothing you do there is saved, and your other canvases aren't touched.
- Importing files or URLs and connecting to databases don't work there.
- Notes can still load images from the web.

A template that downloads data from the web can't be opened yet.

## Keeping a template

Choose **Save as Workspace Folder…**, from the banner or the File menu. You're shown all of the template's SQL first, because a [workspace folder](/guide/workspaces) is yours: its queries run with access to your files and the network every time you open it. Save only what you trust.

The workspace gets the canvas as it is in the window, and the tables as the template has them. Rows you changed with SQL in the template window aren't kept.

## Making a template

A template folder holds `template.json`, `canvas.json` and CSV files. [`sqlgarden template check`](/cli/template) describes the format and checks a folder. To add a template to the Community tab, submit it to [sql.garden-templates](https://github.com/immannino/sql.garden-templates).
