// An assistant's reply kept on the canvas as a log: the question, the queries
// it ran and what it concluded, in a section that reads top to bottom in
// Document view.

import { appendPosition } from './documentOrder'
import { useSchemaStore } from '../stores/schema'

interface Step { tool: string; sql?: string; error?: string }

/** The queries that ran and worked, each once. */
export function loggedQueries(steps: readonly Step[]): string[] {
  return [...new Set(steps.flatMap((s) => (s.tool === 'run_query' && s.sql && !s.error ? [s.sql.trim()] : [])))]
}

// A note that draws an image or HTML can send data to another server, and a
// reply is written by a model that has read the data.
const inert = (markdown: string) => markdown.replace(/!\[/g, '[').replace(/<(?=[A-Za-z!/])/g, '&lt;')

const W = 520
const QUERY_H = 260
const PAD = 20
const HEADER = 40
const GAP = 24
const noteHeight = (text: string) =>
  Math.min(480, 56 + 20 * text.split('\n').reduce((n, line) => n + Math.max(1, Math.ceil(line.length / 68)), 0))

/** Adds the log below everything else, as one undo step. */
export function saveLog(question: string, reply: string, steps: readonly Step[]) {
  const schema = useSchemaStore()
  const at = appendPosition(schema.nodes)
  const stamp = Date.now()
  const names = new Set(schema.nodes.map((n) => n.name))
  const unique = (base: string) => {
    let name = base
    for (let n = 2; names.has(name); n++) name = `${base} ${n}`
    names.add(name)
    return name
  }
  let y = at.y + HEADER
  const place = (h: number) => {
    const box = { x: at.x + PAD, y, w: W, h }
    y += h + GAP
    return box
  }
  const note = (key: string, name: string, content: string) =>
    schema.addMarkdownNode({ id: `ai_log_${stamp}_${key}`, name: unique(name), content, ...place(noteHeight(content)) })

  schema.asOneStep(() => {
    const queries = loggedQueries(steps)
    const height = noteHeight(question) + noteHeight(reply) + queries.length * (QUERY_H + GAP) + GAP + HEADER + PAD
    const title = question.split('\n')[0]
    schema.addSection({
      id: `ai_log_${stamp}`,
      name: unique(title.length > 48 ? `${title.slice(0, 47)}…` : title),
      x: at.x, y: at.y, w: W + 2 * PAD, h: height,
    })
    note('q', 'Question', inert(question))
    queries.forEach((sql, i) => {
      const id = `ai_log_${stamp}_${i}`
      schema.addQueryNode({ id, name: unique(`Step ${i + 1}`), sql, ...place(QUERY_H) })
    })
    note('a', 'Answer', inert(reply))
  })
}
