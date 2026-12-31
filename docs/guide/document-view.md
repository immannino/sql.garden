# Documents and dashboards

Document view displays any canvas as a runnable vertical log — notes, SQL queries with variables and results, charts, and tests in reading order — using the same underlying cards and workspace files. It works in both the desktop app and the web sandbox.

## Switching views

Switch any canvas tab between **Canvas** and **Document** using:

- **Canvas | Views** at the top of the **Layers** sidebar (in the toolbar while the sidebar is closed)
- **View → Document View** (**⇧⌘D** on macOS, **Ctrl+Shift+D** on Windows and Linux)
- The **Canvas** button at the top right of Document view

Which view a canvas is in is kept locally on this machine per workspace and isn't written to workspace files. Switching views never duplicates or changes your cards.

## Card order

The **Layers** list in the left sidebar is the document's outline: the card at the top comes first. [Sections](/guide/nodes#section) are folders that hold what's inside them, including other sections ([groups](/guide/nodes#groups)), and become headings, nested the same way, in Document view and [HTML report export](/guide/menus-shortcuts#toolbars).

Until you arrange the list yourself, the order follows the layout: top to bottom, then left to right, with each section's cards kept under its heading. Moving a card on the canvas moves it in the document.

Drag a row, or use its **↑** and **↓** buttons, and the order you set is kept from then on. Moving cards around the canvas no longer changes it, and new cards and sections go to the end. **⌘Z** / **Ctrl+Z** undoes a move.

## Named views

One canvas can have several documents: say a runbook for on-call and a summary for a weekly review, built from the same cards. **Canvas | Views** is at the top of the **Layers** sidebar. Under **Views**, the dropdown picks which one you're in: **All cards** (the canvas's own document), or a document or dashboard you've made. Choose **New document…** there to make one from what you're looking at, and name it. With the sidebar closed, the switcher moves to the toolbar.

A named view has its own list of cards and its own order:

- Reorder by dragging blocks or rows in **Layers**. The canvas and other views don't change.
- A block's **✕** takes the card out of this view only. The eye in **Layers** adds or removes cards.
- A card you add while in a view goes on the canvas and into that view. Cards added elsewhere don't join it by themselves, unless the view follows a section.
- In **Cards**, press **Follow** beside a [section](/guide/nodes#section) to make the view show what's in it, including cards added or moved there later. Rearranging keeps it following; adding or removing cards yourself stops it.
- What a query shows (SQL, result or both) is chosen per view.
- A section still holds the cards that lie inside it on the canvas, so reordering can't move a card into another section.

Fix a query once and every view shows the change. The **⋯** beside the view's name, both in the dropdown and in its header bar (or a right-click on either), has **Rename** (or double-click the name), **Duplicate** and **Delete view**; **⌘Z** brings a deleted view back. Each view can be [exported](#exporting) on its own. Views also travel with a canvas tab exported as `.sql.garden.json` and with a [template](/guide/templates#creating-a-template). In a [workspace folder](/guide/workspaces), views are saved in `canvas.yml`.

## Finding your place

Click a block and it's selected in Layers too. As you scroll, Layers marks the card at the top of the page and scrolls to keep it in sight, and clicking a row takes you to its block. Switching between Canvas and Document keeps the selected card in view.

- Dragging a section moves its contents with it. Drag several rows at once by selecting them first.
- Dragging a card or section into or out of a section also moves it into or out of the section's box on the canvas, since a section holds whatever lies inside it. The box grows to fit.
- On a canvas you have arranged, **Bring to Front** and **Send to Back** move a card to the end or the start of the list, because cards lower in the list are drawn on top.

In a workspace folder the order is the `order` list in `canvas.yml`, and `manual_order: true` marks a canvas you have arranged.

## Arranging in the document

- **Insert:** hover between two blocks and press **+** to add a note, query, chart or section right there.
- **Move:** hover a block or section heading and drag the handle (**⠿**) to its new place. The lower half of a section heading drops into that section.

These are the same moves as in **Layers**, so they keep the order from then on, and **⌘Z** / **Ctrl+Z** takes one back.

The buttons at the end of the document, and **Add to log** in [Explore](/guide/explore), add to the end.

## Showing and hiding

Hover a row in **Layers** and press the eye to hide that card or section, or right-click it and choose **Hide from Document**. The document and the canvas are hidden separately: the eye changes whichever view you're in. So a setup query can stay on the canvas and out of the write-up.

- Hiding a section hides what's in it.
- Hidden cards stay in Layers, dimmed, and still run, so charts built on a hidden query keep working.
- What's hidden from the document is also left out of the exported report and Markdown. It stays in the workspace files.

## What a query shows

Each query block has **Both**, **Result** and **SQL** buttons. **Result** suits a finished write-up, **SQL** a query that's there to be read or copied. Variables and errors show either way, and the exported report follows the same choice. The Markdown export has no results, so it always includes the SQL.

Block buttons appear when you point at a block or move into it with the keyboard.

## Editing and running in place

- **Notes:** Double-click a note (or click **Edit**) to edit its Markdown in place; press **Esc** or **Done** to return to rendered prose.
- **Queries:** Edit SQL inline, set [query variables](/guide/variables), choose a connection (desktop), and press **Run** (**⌘↵** / **Ctrl+Enter**). Results render in the same sortable, filterable, copyable [results table](/guide/nodes#results-table) used on the canvas and in Explore. Click **+ Chart** on a query block to append a chart linked to it.
- **Charts:** Render from their linked query or inline SQL. Click **Edit chart** to open the properties panel or **Preview** to edit full-screen, and **Run** to refresh their data.
- **Tests:** Show their pass/fail badge and assertion summary, with collapsible SQL and a **Run** button.
- **Exercises:** The prompt, an editor and **Run and check**, with the checks and result. **Open full page** shows it in the [Practice view](/guide/educational#practice-view).

## Nothing runs on open

Opening a workspace or switching to a canvas in Document view never runs queries or charts automatically.

Press **Run all in order** (or **⇧⌘R** / **Ctrl+Shift+R**) to run every read-only query, inline chart, data-linked chart, and test sequentially from top to bottom. Each card runs through the exact same path as its own **Run** button — honoring [workspace trust review](/guide/workspaces), [template locking](/guide/templates), [query variable binding](/guide/variables), and read-only Postgres server transactions. Queries that write data are skipped and flagged so you can run them explicitly with their own **Run** button.

## Logging from Explore

In an [Explore](/guide/explore) query pane, click **Add to log** to append the query (along with its target connection and typed variable values) as a new query card at the end of the active canvas and switch to Document view. Use this during ad-hoc exploration or incident triage to promote scratchpad queries into a readable, rerunnable log.

## View and Edit

Every document and dashboard has a **View | Edit** switch in its header. **View** is for reading: you can run cards and fill in their variables, and nothing moves. **Edit** is where you arrange cards, change SQL, notes and charts, and choose what's in the view. Documents open in **Edit** and dashboards in **View**; a new view starts in **Edit**. The choice is remembered on this computer and isn't written to the workspace.

In a named view, **Cards** lists everything on the canvas with a checkbox each. Ticking a section ticks what's in it, and **All** and **None** do the lot.

## Side by side

In a named document, drag a block by its **⠿** handle onto the left or right edge of another to put them in a row of up to four, then drag the line between them to resize. Drop it above or below to give it a row of its own. While you drag, a line shows where the card will land: upright beside another, or across for a row of its own. Let go once you see it. Blocks stay within their section. **All cards** is always one column.

## Dashboards

A dashboard is a view that draws cards as a grid. Choose **New dashboard…** from the dropdown under **Canvas | Views**. It starts with the queries, charts, tests, notes and sections you were looking at; tables and imports stay on the canvas.

- **Arrange:** in **Edit**, drag a tile by its title. Drop it on another's left or right edge to put them in a row, or above or below to give it a row of its own.
- **Resize:** drag a tile's right edge, or focus it and use the arrow keys. In a row, the tile to the right gives or takes the difference. A narrow window stacks the tiles.
- **Choose cards:** in **Edit**, tick them under **Cards**. **✕** takes a tile off the dashboard without deleting the card, and the eye in **Layers** does both too.
- **Filters:** a [query variable](/guide/variables) used by any tile gets an input above the grid. Values apply when you press **Apply**, and the filtered results stay on the dashboard: the canvas cards keep their own.
- **Refresh:** **Run all** re-runs every read-only tile, and **Refresh** repeats that every 30 seconds, 1 minute or 5 minutes while the dashboard is on screen.

SQL that writes data never runs by itself or from **Run all**; press **▶** on its tile. A query file's card waits to be run once before refreshing includes it.

## Exporting

The **⋯** beside a view's name, on a document or a dashboard, exports that view:

- **Export as HTML…** saves one self-contained page with the view's cards, results and charts. Cards keep their rows and widths (stacked on a phone), and a dashboard leaves out its SQL. A filtered dashboard exports what it shows and names the filters.
- **Export as Markdown…** saves the notes and SQL in the view's order, without results.
- **Export as PDF…** opens the HTML page with the print dialog up, so you can save it as a PDF. On desktop it opens in your browser; it isn't available in a [template](/guide/templates) window.

**File → Export Report…** (**⌘E** / **Ctrl+E**) and **File → Export as Markdown…** do the same for whatever is on screen, or for the whole canvas.
