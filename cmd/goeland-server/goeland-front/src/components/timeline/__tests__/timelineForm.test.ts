import type { TimelineEntry } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { writtenByAgent } from '../timelineForm'

/** An entry with only the metadata these tests read. */
function entry (metadata?: Record<string, unknown>): TimelineEntry {
  return { metadata } as TimelineEntry
}

describe('timeline entries written by an agent (GLD-097)', () => {
  it('reads the mark the server sets', () => {
    expect(writtenByAgent(entry({ origin: 'AGENT', via: 'MCP' }))).toBe(true)
    expect(writtenByAgent(entry({ event: 'CASE_STATUS_CHANGED' }))).toBe(false)
    expect(writtenByAgent(entry())).toBe(false)
  })
})
