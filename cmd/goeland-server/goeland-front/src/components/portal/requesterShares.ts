import type { RequesterShare, TimelineDocumentLink, TimelineEntry } from '@/api/types'
import { metadataText } from '@/components/timeline/timelineForm'

/**
 * Pure rules of sharing with the requester (GLD-086), mirroring the server:
 * only a validated or locked entry visible to the participants, neither a
 * SYSTEM entry nor an AI proposal, may be shared; a share is never withdrawn.
 */

/** Ids already shared with the requester of a case. */
export interface ShareIndex {
  entries: Set<string>
  versions: Set<string>
}

/** Indexes the shares of a case by entry and by document version. */
export function indexShares (shares: RequesterShare[]): ShareIndex {
  const index: ShareIndex = { entries: new Set(), versions: new Set() }
  for (const s of shares) {
    if (s.entryId) {
      index.entries.add(s.entryId)
    }
    if (s.documentVersionId) {
      index.versions.add(s.documentVersionId)
    }
  }
  return index
}

/** Whether the citizen wrote the entry through the portal (its answer). */
export function fromRequester (entry: TimelineEntry): boolean {
  return metadataText(entry.metadata, 'origin') === 'REQUESTER'
}

/** Whether the entry may be shared at all (server rule, before any share). */
export function isShareableEntry (entry: TimelineEntry): boolean {
  const frozen = entry.status === 'TIMELINE_ENTRY_STATUS_VALIDATED' || entry.status === 'TIMELINE_ENTRY_STATUS_LOCKED'
  const kind = entry.entryType !== 'TIMELINE_ENTRY_TYPE_SYSTEM' && entry.entryType !== 'TIMELINE_ENTRY_TYPE_AI_PROPOSAL'
  return frozen && kind && entry.visibility === 'TIMELINE_VISIBILITY_CASE_PARTICIPANTS'
}

/** The documents an entry cites with a pinned version not yet shared, offered with the entry. */
export function unsharedCitedVersions (entry: TimelineEntry, index: ShareIndex): TimelineDocumentLink[] {
  return (entry.documents ?? []).filter(d => !!d.documentVersionId && !!d.documentLabel && !index.versions.has(d.documentVersionId))
}
