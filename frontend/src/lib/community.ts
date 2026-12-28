import { ListCommunityTemplates, OpenCommunityTemplate } from '../../bindings/sql.garden/app'
import type { CommunityTemplate } from '../../bindings/sql.garden/models'

export type { CommunityTemplate }

export async function listCommunityTemplates(): Promise<CommunityTemplate[]> {
  return (await ListCommunityTemplates()) ?? []
}

export async function openCommunityTemplate(id: string): Promise<void> {
  await OpenCommunityTemplate(id)
}

export function hasWebDataHosts(t: CommunityTemplate): boolean {
  return Array.isArray(t.webDataHosts) && t.webDataHosts.length > 0
}

export function collectTags(templates: CommunityTemplate[]): string[] {
  const tags = new Set<string>()
  for (const t of templates) {
    for (const tag of t.tags ?? []) {
      const trimmed = tag.trim()
      if (trimmed) tags.add(trimmed)
    }
  }
  return [...tags].sort((a, b) => a.localeCompare(b))
}

export function filterCommunityTemplates(
  templates: CommunityTemplate[],
  query: string,
  selectedTag: string | null,
): CommunityTemplate[] {
  const q = query.trim().toLowerCase()
  return templates.filter((t) => {
    if (selectedTag && !(t.tags ?? []).some((tag) => tag.trim() === selectedTag)) {
      return false
    }
    if (!q) return true
    const haystack = [
      t.title,
      t.description,
      t.author,
      t.license,
      ...(t.tags ?? []),
    ]
      .join(' ')
      .toLowerCase()
    return haystack.includes(q)
  })
}
