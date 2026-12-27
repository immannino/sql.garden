// Whether two lists of saved cards say the same thing. A reload from a folder
// can reorder cards and keys, and leave out what was empty.

type Card = Record<string, unknown>

const empty = (v: unknown) => v === undefined || v === null || v === '' || v === false

function canonical(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(canonical)
  if (!v || typeof v !== 'object') return v
  return Object.fromEntries(Object.entries(v as Card)
    .filter(([, x]) => !empty(x))
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map(([k, x]) => [k, canonical(x)]))
}

// An auto-sized card's size is measured again, not something the file says.
const card = ({ w, h, ...rest }: Card) => JSON.stringify(canonical(rest.autoSize === false ? { ...rest, w, h } : rest))

export function sameCards(a: Card[], b: Card[]): boolean {
  if (a.length !== b.length) return false
  const sorted = (list: Card[]) => list.map(card).sort()
  const other = sorted(b)
  return sorted(a).every((c, i) => c === other[i])
}
