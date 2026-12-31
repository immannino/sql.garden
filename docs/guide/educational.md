# Educational / Exercise Packs

Exercise nodes let you build interactive SQL lessons right on the canvas. Students write SQL inside a node, click **Run**, and get immediate pass/fail feedback for each check. You can chain exercises into a sequence, reveal explanation text on completion, and export the whole tab as a `.sql.garden.json` file to share.

## Exercise node basics

Each exercise node contains:

- **Prompt:** Markdown instructions shown to the student (for example, *"Write a query that returns all rows from `products`"*).
- **SQL editor:** Starter SQL pre-filled for the student (for example, `SELECT ??? FROM products`).
- **Checks:** One or more validators evaluated against the query's output.
- **Success text:** Optional Markdown revealed once all checks pass.

Add one with **Insert → Exercise** (press **E** on the canvas), the **+** menu in the bottom toolbar, right-click → **Add Exercise**, or the `add_exercise_node` MCP tool.

## Edit mode vs. student mode

Click the pencil icon in the node header to toggle between modes:

| Mode | What you see |
|------|-------------|
| **Edit** | Prompt editor, success text editor, Next lesson selector, and check configuration |
| **Student** | Read-only prompt, SQL editor, Run button, check results, and success text on pass |

## Configuring checks

Open the **Checks** section in Edit mode. Each check has a kind and optional parameters:

| Kind | Validates |
|------|-----------|
| `row_count` | Returned row count matches a comparison (`==`, `>=`, `<=`, `>`, `<`) |
| `non_empty` | Query returns at least one row |
| `no_nulls` | Specified column contains no `NULL` values |
| `column_exists` | Output includes a column with the given name |
| `column_value` | A SQL expression evaluated against the result matches an expected value (with optional numeric tolerance) |
| `set_match` | Output rows match an expected result set (order-independent) |
| `sql_pattern` | Student's SQL matches a required keyword or pattern |

You can attach multiple checks to a node. All of them must pass to complete the exercise.

## Practice view

**View → Practice Exercises**, or **Practice one at a time** in the Exercises panel, shows the canvas's exercises one to a page: the prompt, a larger editor, the checks and result, and the first rows of the tables the exercise uses. Move with **Previous** and **Next**, or pick from the list, which marks what you've solved. **Esc** goes back to the canvas.

It works on the same exercise nodes, so SQL you write here is in the node too. Exercises linked with **Next lesson** appear in that order, others from top to bottom.

In a [document view](/guide/document-view), an exercise can be worked where it sits: write SQL and **Run and check**, or **Open full page** to go to it in the Practice view. An exported report includes the question, not the SQL.

## Chaining exercises

Link exercises into a sequence using **Next lesson**. Once a student passes an exercise, a **Next →** button appears in the footer and scrolls the canvas to the next node.

To chain exercises:
1. Switch the current exercise to Edit mode.
2. Choose the next node in the **Next lesson** dropdown.
3. Repeat for each step in the sequence.

The **Exercises Panel** in the left rail lists the chain in order and tracks overall progress.

## Success text

Success text renders in the right panel of an exercise node after all checks pass. Use it to explain the concept, highlight alternatives, or link to further reading.

In Edit mode, enter standard Markdown (bold, code fences, lists, links) in the **Success text** field.

## Exercises Panel

Open the panel with **⇧⌘E** (macOS), **View → Exercises Panel**, or the checklist icon in the left rail. It displays:

- All exercise nodes on the active canvas, in chain order
- Pass, fail, or pending status for each exercise
- Attempt count and pass rate per exercise
- Overall progress bar
- A 🎉 banner once every exercise passes

Attempts and results are kept on your machine, separately for each workspace, and are never written into the workspace's files. **Reset** clears them for the canvas's exercises.

Click any row to focus that node on the canvas.

## Exporting an exercise pack

Right-click a canvas tab and select **Export tab as .sql.garden.json**. This downloads a single JSON bundle containing every node on the tab (query, markdown, and exercise nodes) along with prompts, starter SQL, checks, success text, and next-lesson links.

## Importing a pack

Right-click the canvas and select **Import nodes from .sql.garden.json…** (on desktop, you can also drag and drop the file onto the canvas). The pack's nodes are added to the active tab.

Before importing, sql.garden displays all SQL inside the bundle, notes when each piece runs, and flags queries that access files, touch the network, or write data. Because queries and charts run immediately on import, only import packs from sources you trust. SQL inside exercise checks is collapsed by default so it doesn't spoil answers. The same review prompt appears for `sqlgarden://import` links and nodes pasted from another window.

If the bundle defines a table whose name already exists on your canvas, the imported table is renamed (for example, `orders_2`) so your existing table isn't overwritten.

Importing works in both the desktop app and the [web sandbox](https://sql.garden/sandbox). To distribute a pack publicly, host the `.sql.garden.json` file anywhere (GitHub Gist, S3, or a static site) and have students import it.

## Creating a pack with MCP

You can author lessons through the `add_exercise_node` MCP tool:

```json
{
  "name": "ex1_select_all",
  "sql": "SELECT ??? FROM products",
  "prompt": "Write a SELECT query that returns **all rows** from the `products` table.",
  "success_text": "`SELECT *` returns every column. You can also list specific column names.",
  "next_id": "mcp_ex2_where_clause",
  "canvas_id": "canvas_lesson_1"
}
```

A typical workflow:
1. Call `create_canvas` to create a dedicated tab for the lesson.
2. Call `add_markdown_node` to add an intro card with context and attribution.
3. Call `add_exercise_node` for each exercise, passing `next_id` to chain them.
4. Call `fit_view` to frame the canvas.
5. Right-click the tab → **Export tab as .sql.garden.json** to export the finished pack.

## Attribution and licensing

If your exercise pack adapts third-party content or datasets, add a markdown node crediting the source. For example, sql.garden's built-in SQLBolt sample includes:

> Exercises adapted from [SQLBolt](https://sqlbolt.com) by Nick Ciubotariu, used for educational purposes. For more interactive SQL lessons, visit sqlbolt.com.

Check the original license before redistributing adapted material.
