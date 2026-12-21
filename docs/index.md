---
layout: home

hero:
  name: "🌱 sql.garden"
  text: "An infinite canvas for your data"
  tagline: Query, chart and explore with DuckDB running on your machine. Let AI agents build alongside you over MCP. Your data never leaves your machine.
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
    details: DuckDB runs in-process. No servers, no cloud, no latency. Query Parquet, CSV, JSON and live databases at native speed.
  - icon: 🌱
    title: Infinite canvas
    details: Place queries, charts, tables and notes anywhere. Pan, zoom and group them into sections. Build dashboards that match how you think.
    link: /guide/nodes
    linkText: Nodes
  - icon: 📊
    title: Charts
    details: Bar, line, area, scatter, histogram, box plot, Sankey, pie, stat tiles and Mermaid diagrams. Tune a chart in a full-size preview, then export it as PNG or SVG.
    link: /guide/nodes#chart-node
    linkText: Chart types
  - icon: 🤖
    title: MCP and AI agents
    details: sql.garden runs a local MCP server. Connect Claude, Cursor or Windsurf and let agents query data, build charts and add nodes.
    link: /mcp/overview
    linkText: MCP overview
  - icon: ☁️
    title: Connections and S3
    details: Connect to Postgres, MySQL, SQLite and DuckDB files. Import straight from S3, R2 or MinIO. Secrets are kept in your OS credential store.
    link: /guide/connections
    linkText: Connections
  - icon: 📁
    title: Workspace folders
    details: Keep canvases as plain SQL, Markdown and YAML files. Review them in git, and let agents edit them directly.
    link: /guide/workspaces
    linkText: Workspaces
  - icon: ⌨️
    title: CLI and CI
    details: The sqlgarden command creates workspaces, runs queries from a terminal, and runs a workspace's tests in CI.
    link: /cli/
    linkText: CLI reference
  - icon: 📄
    title: Reports
    details: Export a canvas as one self-contained HTML page with its notes, results, charts and test results. Print it to PDF.
    link: /guide/nodes#export-a-report
    linkText: Export a report
---
