---
layout: home

hero:
  name: "🌱 sql.garden"
  text: "An infinite canvas for your data"
  tagline: Query, chart, and explore with DuckDB running locally. Let AI agents build alongside you over MCP. Your data stays on your machine.
  actions:
    - theme: brand
      text: Download
      link: /guide/installation
    - theme: alt
      text: Try in Browser
      link: https://sql.garden/sandbox
    - theme: alt
      text: Get Started
      link: /guide/introduction

features:
  - icon:
      src: /duckdb-logo.svg
      width: 32
      height: 32
    title: Local DuckDB
    details: DuckDB runs in-process on your machine. Query Parquet, CSV, JSON, and live databases at native speed without a server or cloud setup.
  - icon: 🌱
    title: Infinite canvas
    details: Place queries, charts, tables, and notes anywhere. Pan, zoom, and group nodes into sections to organize your work visually.
    link: /guide/nodes
    linkText: Nodes
  - icon: 📊
    title: Charts
    details: Bar, line, area, scatter, histogram, box plot, Sankey, pie, stat tiles, and Mermaid diagrams. Fine-tune charts in a full-size preview and export as PNG or SVG.
    link: /guide/nodes#chart-node
    linkText: Chart types
  - icon: 🤖
    title: MCP and AI agents
    details: sql.garden runs a local MCP server. Connect Claude, Cursor, or Windsurf so agents can query data, build charts, and edit the canvas.
    link: /mcp/overview
    linkText: MCP overview
  - icon: ☁️
    title: Connections and S3
    details: Connect to Postgres, MySQL, SQLite, and DuckDB files, or import directly from S3, R2, and MinIO. Credentials stay in your OS credential store.
    link: /guide/connections
    linkText: Connections
  - icon: 📁
    title: Workspace folders
    details: Store canvases as plain SQL, Markdown, and YAML files. Version them in git and edit them with your editor or an AI agent.
    link: /guide/workspaces
    linkText: Workspaces
  - icon: ⌨️
    title: CLI and CI
    details: Use the sqlgarden CLI to create workspaces, run queries from the terminal, lint files, and run data tests in CI.
    link: /cli/
    linkText: CLI reference
  - icon: 🧭
    title: Documents and dashboards
    details: Read a canvas top to bottom as a runnable document, or lay chosen cards out as a dashboard with filters and refresh. Both use the same cards.
    link: /guide/document-view
    linkText: Views
  - icon: 📄
    title: Reports
    details: Export a canvas as a self-contained HTML page with notes, results, charts, and test results. Print it directly to PDF.
    link: /guide/nodes#export-a-report
    linkText: Export a report
---
