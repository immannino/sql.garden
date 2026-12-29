import { defineConfig } from 'vitepress'

const SITE = 'https://sql.garden'
// Link previews need absolute addresses. scripts/social-card renders the image.
const CARD = `${SITE}/og.png`
const CARD_ALT = 'sql.garden: an infinite canvas for your data, showing a line chart and a bar chart'

export default defineConfig({
  title: 'sql.garden',
  description: 'An infinite canvas for your data',
  base: '/',
  outDir: './.vitepress/dist',

  // What a link to each page shows on X, Slack, LinkedIn and the like.
  transformHead({ pageData, title, description }) {
    const path = pageData.relativePath.replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '')
    const url = `${SITE}/${path}`
    const meta = (key: 'property' | 'name', name: string, content: string): [string, Record<string, string>] =>
      ['meta', { [key]: name, content }]
    return [
      ['link', { rel: 'canonical', href: url }],
      meta('property', 'og:type', 'website'),
      meta('property', 'og:site_name', 'sql.garden'),
      meta('property', 'og:locale', 'en_US'),
      meta('property', 'og:url', url),
      meta('property', 'og:title', title),
      meta('property', 'og:description', description),
      meta('property', 'og:image', CARD),
      meta('property', 'og:image:width', '1200'),
      meta('property', 'og:image:height', '630'),
      meta('property', 'og:image:alt', CARD_ALT),
      meta('name', 'twitter:card', 'summary_large_image'),
      meta('name', 'twitter:title', title),
      meta('name', 'twitter:description', description),
      meta('name', 'twitter:image', CARD),
      meta('name', 'twitter:image:alt', CARD_ALT),
    ]
  },

  head: [
    ['link', { rel: 'icon', href: 'data:image/svg+xml,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 100 100%22><text y=%22.9em%22 font-size=%2290%22>🌱</text></svg>' }],

    ['script', {src: '//gc.zgo.at/count.js', 'data-goatcounter': 'https://sqlgarden.goatcounter.com/count', async: 'true' }]
  ],

  themeConfig: {
    logo: { src: '/logo.svg', width: 24, height: 24 },
    siteTitle: 'sql.garden',

    nav: [
      { text: 'Documentation', link: '/guide/introduction.md' },
      { text: 'CLI', link: '/cli/' },
      { text: 'Sandbox', link: 'https://sql.garden/sandbox' },
      { text: 'Download', link: 'https://github.com/immannino/sql.garden/releases/latest' },
    ],

    sidebar: [
      {
        text: 'Getting Started',
        items: [
          { text: 'Introduction', link: '/guide/introduction' },
          { text: 'Installation', link: '/guide/installation' },
          { text: 'Quick Start', link: '/guide/quickstart' },
        ],
      },
      {
        text: 'Canvas',
        items: [
          { text: 'Nodes', link: '/guide/nodes' },
          { text: 'Query variables', link: '/guide/variables' },
          { text: 'Query files', link: '/guide/queries' },
          { text: 'Menus and Shortcuts', link: '/guide/menus-shortcuts' },
          { text: 'Explore tab', link: '/guide/explore' },
          { text: 'Documents and dashboards', link: '/guide/document-view' },
          { text: 'Connections', link: '/guide/connections' },
          { text: 'Import Data', link: '/guide/import' },
          { text: 'Educational / Exercise Packs', link: '/guide/educational' },
          { text: 'Workspace Folders', link: '/guide/workspaces' },
          { text: 'Templates', link: '/guide/templates' },
          { text: 'AI assistant', link: '/guide/assistant' },
        ],
      },
      {
        text: 'sqlgarden CLI',
        items: [
          { text: 'Overview', link: '/cli/' },
          { text: 'Common tasks', link: '/cli/recipes' },
          {
            text: 'Commands',
            collapsed: false,
            items: [
              { text: 'init', link: '/cli/init' },
              { text: 'open', link: '/cli/open' },
              { text: 'new', link: '/cli/new' },
              { text: 'run', link: '/cli/run' },
              { text: 'info', link: '/cli/info' },
              { text: 'ls', link: '/cli/ls' },
              { text: 'import', link: '/cli/import' },
              { text: 'test', link: '/cli/test' },
              { text: 'lint', link: '/cli/lint' },
              { text: 'audit', link: '/cli/audit' },
              { text: 'template', link: '/cli/template' },
              { text: 'connection', link: '/cli/connection' },
              { text: 'config', link: '/cli/config' },
              { text: 'env', link: '/cli/env' },
              { text: 'upgrade', link: '/cli/upgrade' },
              { text: 'version', link: '/cli/version' },
            ],
          },
        ],
      },
      {
        text: 'MCP / AI',
        items: [
          { text: 'Overview', link: '/mcp/overview' },
          { text: 'Configuration', link: '/mcp/configuration' },
          { text: 'Tool Reference', link: '/mcp/tools' },
        ],
      },
    ],

    socialLinks: [
      { icon: 'github', link: 'https://github.com/immannino/sql.garden' },
    ],

    footer: {
      message: 'Released under the GPL v3 License.',
      copyright: 'Copyright © 2024–2026 Tony Mannino',
    },

    search: {
      provider: 'local',
    },
  },
})
