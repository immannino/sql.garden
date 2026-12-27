import { readdirSync, readFileSync, statSync } from 'node:fs'
import { basename, join } from 'node:path'
import { expect, it } from 'vitest'

// DOMPurify doesn't work in happy-dom, so what it removes can't be tested
// here; check that in a real browser.

// A new marked.parse() call would skip the sanitizer.
it('is the only place that calls marked', () => {
  const files = (dir: string): string[] => readdirSync(dir).flatMap((f) => {
    const p = join(dir, f)
    return statSync(p).isDirectory() ? files(p) : [p]
  })
  const markedImport = /(?:from\s+|import\s*\(\s*)['"]marked['"]/
  const users = files(join(__dirname, '..')).filter((f) => /\.(ts|vue)$/.test(f) && markedImport.test(readFileSync(f, 'utf8')))
  expect(users.map((f) => basename(f)).filter((f) => f !== 'markdown.test.ts')).toEqual(['markdown.ts'])
})
