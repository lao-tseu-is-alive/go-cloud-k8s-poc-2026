import { describe, expect, it } from 'vitest'
import { mergeEdit } from '@/utils/editMerge'

describe('mergeEdit (GLD-106)', () => {
  const base = { title: 'Permis', description: 'Avant', tags: ['a'] }

  it('keeps the other person\'s change of a field the edit left alone', () => {
    const result = mergeEdit(base, { ...base, title: 'Permis modifié' }, { ...base, description: 'Après' })
    expect(result.conflicts).toEqual([])
    expect(result.merged).toEqual({ title: 'Permis modifié', description: 'Après', tags: ['a'] })
  })

  it('reports a field both changed to different values', () => {
    const result = mergeEdit(base, { ...base, title: 'Mien' }, { ...base, title: 'Sien' })
    expect(result.conflicts).toEqual(['title'])
  })

  it('accepts the same change made twice, and compares arrays by value', () => {
    const result = mergeEdit(base, { ...base, tags: ['a', 'b'] }, { ...base, tags: ['a', 'b'] })
    expect(result.conflicts).toEqual([])
    expect(result.merged.tags).toEqual(['a', 'b'])
  })

  it('treats a missing value and undefined alike, and keeps fields only mine has', () => {
    const result = mergeEdit<Record<string, unknown>>({ title: 'x' }, { title: 'x', reason: 'pourquoi' }, { title: 'x', parentId: undefined })
    expect(result.conflicts).toEqual([])
    expect(result.merged.reason).toBe('pourquoi')
  })
})
