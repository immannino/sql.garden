import DOMPurify from 'dompurify'
import { marked } from 'marked'

/**
 * Markdown as HTML that is safe to put in the page. Notes and exercise text
 * can come from an imported canvas, a workspace folder or an AI agent, and a
 * script in the app's page could call every method the app binds. So never
 * pass marked's output to v-html or innerHTML directly.
 */
export function renderMarkdown(source: string | undefined): string {
  return DOMPurify.sanitize(String(marked.parse(source || '')), {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ['style', 'form'], // <style> would restyle the whole app
  })
}
