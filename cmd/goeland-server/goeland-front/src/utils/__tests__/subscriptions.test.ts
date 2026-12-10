import { describe, expect, it } from 'vitest'
import {
  CASE_EVENTS,
  DEFAULT_CASE_EVENTS,
  DEFAULT_TYPE_EVENTS,
  eventKey,
  orderedEvents,
  periodParts,
  sendsAtHour,
  subscriptionLink,
  TYPE_EVENTS,
} from '../subscriptions'

describe('subscriptions', () => {
  it('offers new cases to a type only, and the server\'s defaults', () => {
    expect(CASE_EVENTS).not.toContain('NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED')
    expect(TYPE_EVENTS[0]).toBe('NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED')
    expect(DEFAULT_CASE_EVENTS).toEqual([
      'NOTIFICATION_SUBSCRIPTION_EVENT_ENTRY_ADDED',
      'NOTIFICATION_SUBSCRIPTION_EVENT_ENTRY_VALIDATED',
      'NOTIFICATION_SUBSCRIPTION_EVENT_DOCUMENT_ADDED',
    ])
    expect(DEFAULT_TYPE_EVENTS).toEqual(['NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED'])
  })

  it('names the events and orders them', () => {
    expect(eventKey('NOTIFICATION_SUBSCRIPTION_EVENT_CIRCULATION_ANSWER')).toBe('circulationAnswer')
    expect(orderedEvents(['NOTIFICATION_SUBSCRIPTION_EVENT_TASK', 'NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED']))
      .toEqual(['NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED', 'NOTIFICATION_SUBSCRIPTION_EVENT_TASK'])
  })

  it('says a period in hours, days or a week', () => {
    expect(periodParts(4)).toEqual({ unit: 'hours', n: 4 })
    expect(periodParts(24)).toEqual({ unit: 'days', n: 1 })
    expect(periodParts(48)).toEqual({ unit: 'days', n: 2 })
    expect(periodParts(168)).toEqual({ unit: 'week', n: 1 })
    expect(periodParts(36)).toEqual({ unit: 'hours', n: 36 })
    expect(sendsAtHour(48)).toBe(true)
    expect(sendsAtHour(12)).toBe(false)
  })

  it('links a case by its stable reference', () => {
    expect(subscriptionLink({ id: '1', caseId: 'c1', caseBusinessRefNamespace: 'OPC', caseBusinessRef: '2026-000001' }))
      .toBe('/cases/ref/OPC/2026-000001')
    expect(subscriptionLink({ id: '1', caseId: 'c1' })).toBe('/cases/c1')
    expect(subscriptionLink({ id: '1', caseTypeCode: 'OPC_DEMANDE_PC' })).toBeUndefined()
  })
})
