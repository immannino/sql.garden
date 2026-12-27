import { describe, expect, it } from 'vitest'
import { collectTags, filterCommunityTemplates, type CommunityTemplate } from './community'

const tmpl = (id: string, tags: string[]): CommunityTemplate => ({
  id,
  title: id,
  description: '',
  author: '',
  license: '',
  tags,
  webDataHosts: [],
} as unknown as CommunityTemplate)

describe('community tag filtering', () => {
  it('matches tags that had surrounding whitespace when collected', () => {
    const templates = [tmpl('a', [' analytics ']), tmpl('b', ['finance'])]
    const tags = collectTags(templates)
    expect(tags).toEqual(['analytics', 'finance'])
    expect(filterCommunityTemplates(templates, '', 'analytics').map((t) => t.id)).toEqual(['a'])
  })
})
