# AI assistant

The desktop app has a chat panel that can answer questions about your data and build cards on the canvas. It's off until you enable it and add your own Anthropic or OpenAI API key in the panel's settings. Your messages, and whatever the assistant reads to answer them (table and column names, rows, card text), are sent to that provider.

Under each reply, **steps** lists what it did and the SQL it ran, including anything that failed or was refused. A query it ran can be added to the canvas from there.

**Save as log** on a reply keeps the whole answer: a section on the canvas holding your question, each query that ran and the reply, in that order. It reads top to bottom in [Document view](/guide/document-view), and one undo removes it. Images and HTML in the reply are saved as plain text, so the note loads nothing.

## What it can change

By default the assistant only reads your data and adds things:

- runs queries that only read
- adds query, chart, note, test, exercise and section cards, and new canvases
- moves the view to a card or canvas

Turn on **Allow changes**, under the message box, to also let it import data, edit or delete cards and canvases, and run SQL that changes data. It's off again each time the app starts.

With it off, a query is refused if it isn't a single `SELECT` over tables and views that exist. That rules out reading files or URLs, such as `read_csv` or `FROM 'data.csv'`. Notes it writes can't contain images or HTML. SQL for a Postgres server runs in a read-only transaction.

The limits matter because text inside your data can try to instruct the assistant. Leave **Allow changes** off when working with data you didn't write.

The [MCP server](/mcp/overview) is not affected by this switch: what an MCP client may do is decided by that client.
