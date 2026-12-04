import type { TimelineEntry } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { fromRequester, indexShares, isShareableEntry, unsharedCitedVersions } from '@/components/portal/requesterShares'

function entry (over: Partial<TimelineEntry> = {}): TimelineEntry {
  return {
    id: 'e1',
    caseId: 'c1',
    body: 'Merci de fournir le plan de situation.',
    entryType: 'TIMELINE_ENTRY_TYPE_REQUEST',
    status: 'TIMELINE_ENTRY_STATUS_VALIDATED',
    visibility: 'TIMELINE_VISIBILITY_CASE_PARTICIPANTS',
    ...over,
  }
}

describe('isShareableEntry', () => {
  it('accepts a validated or locked entry visible to the participants', () => {
    expect(isShareableEntry(entry())).toBe(true)
    expect(isShareableEntry(entry({ status: 'TIMELINE_ENTRY_STATUS_LOCKED' }))).toBe(true)
  })

  it('refuses a draft, a withdrawn entry, an internal note, a SYSTEM entry or an AI proposal', () => {
    expect(isShareableEntry(entry({ status: 'TIMELINE_ENTRY_STATUS_DRAFT' }))).toBe(false)
    expect(isShareableEntry(entry({ status: 'TIMELINE_ENTRY_STATUS_WITHDRAWN' }))).toBe(false)
    expect(isShareableEntry(entry({ visibility: 'TIMELINE_VISIBILITY_INTERNAL' }))).toBe(false)
    expect(isShareableEntry(entry({ visibility: 'TIMELINE_VISIBILITY_RESTRICTED' }))).toBe(false)
    expect(isShareableEntry(entry({ entryType: 'TIMELINE_ENTRY_TYPE_SYSTEM' }))).toBe(false)
    expect(isShareableEntry(entry({ entryType: 'TIMELINE_ENTRY_TYPE_AI_PROPOSAL' }))).toBe(false)
  })
})

describe('shares', () => {
  const index = indexShares([
    { id: 's1', caseId: 'c1', entryId: 'e0' },
    { id: 's2', caseId: 'c1', documentId: 'd1', documentVersionId: 'v1', versionNo: 1 },
  ])

  it('indexes entries and versions', () => {
    expect(index.entries.has('e0')).toBe(true)
    expect(index.versions.has('v1')).toBe(true)
    expect(index.entries.has('v1')).toBe(false)
  })

  it('offers the pinned, readable, not yet shared versions an entry cites', () => {
    const cited = unsharedCitedVersions(entry({
      documents: [
        { id: 'l1', documentId: 'd1', documentLabel: 'Plan', documentVersionId: 'v1', documentVersionNo: 1 },
        { id: 'l2', documentId: 'd2', documentLabel: 'Lettre', documentVersionId: 'v2', documentVersionNo: 3 },
        { id: 'l3', documentId: 'd3', documentLabel: 'Brouillon' },
        { id: 'l4', documentId: 'd4', documentVersionId: 'v4', documentVersionNo: 1 },
      ],
    }), index)
    expect(cited.map(d => d.documentVersionId)).toEqual(['v2'])
  })

  it('recognizes the citizen answer by its origin', () => {
    expect(fromRequester(entry({ metadata: { origin: 'REQUESTER' } }))).toBe(true)
    expect(fromRequester(entry({ metadata: { origin: 'AGENT' } }))).toBe(false)
    expect(fromRequester(entry())).toBe(false)
  })
})
