// A card made by hand starts empty, ready to be typed into. Its editor isn't
// mounted until the next render, so the wish is left here for it to pick up.

let wanted: { id: string; at: number } | null = null

/** How long a new card has to mount before the wish lapses. */
const PATIENCE_MS = 2000

export function focusEditorOf(id: string) {
  wanted = { id, at: Date.now() }
}

/** True once, for the card that was asked for. */
export function takeEditorFocus(id: string): boolean {
  if (wanted?.id !== id) return false
  const fresh = Date.now() - wanted.at < PATIENCE_MS
  wanted = null
  return fresh
}
