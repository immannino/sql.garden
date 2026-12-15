/**
 * Writes a .sql.garden.json stress fixture for profiling in the real app.
 *   npm run perf:fixture -- [count] [outFile]
 * Import it via the canvas menu → "Import nodes from .sql.garden.json…".
 */
import { writeFileSync } from 'node:fs'
import { stressNodes } from './stressNodes.ts'

const count = Number(process.argv[2] ?? 500)
const out = process.argv[3] ?? `stress_${count}.sql.garden.json`
writeFileSync(out, JSON.stringify({ version: 1, exportedAt: new Date().toISOString(), nodes: stressNodes({ count }) }, null, 2))
console.log(`wrote ${out} (${count} nodes + sections)`)
