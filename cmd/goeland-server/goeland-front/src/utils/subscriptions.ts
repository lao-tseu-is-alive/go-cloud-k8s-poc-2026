/**
 * Subscriptions (GLD-111) on screen: the events one can follow, their
 * defaults, the digest periods offered and where a subscription leads. The
 * defaults mirror the server's (internal/notification DefaultCaseEvents,
 * DefaultTypeEvents), which it applies to a subscription naming none.
 */
import type { NotificationSubscription, NotificationSubscriptionEvent } from '@/api/types'

/** The events of a case, in display order. */
export const CASE_EVENTS: NotificationSubscriptionEvent[] = [
  'NOTIFICATION_SUBSCRIPTION_EVENT_ENTRY_ADDED',
  'NOTIFICATION_SUBSCRIPTION_EVENT_ENTRY_VALIDATED',
  'NOTIFICATION_SUBSCRIPTION_EVENT_DOCUMENT_ADDED',
  'NOTIFICATION_SUBSCRIPTION_EVENT_CASE_STATUS',
  'NOTIFICATION_SUBSCRIPTION_EVENT_TASK',
  'NOTIFICATION_SUBSCRIPTION_EVENT_CIRCULATION_ANSWER',
  'NOTIFICATION_SUBSCRIPTION_EVENT_CITIZEN_ANSWER',
]

/** The events of a case type: its new cases first, then those of every case. */
export const TYPE_EVENTS: NotificationSubscriptionEvent[] = ['NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED', ...CASE_EVENTS]

/** Checked when one starts following a case. */
export const DEFAULT_CASE_EVENTS: NotificationSubscriptionEvent[] = CASE_EVENTS.slice(0, 3)

/** Checked when one starts following a type: every event of every case would be a flood. */
export const DEFAULT_TYPE_EVENTS: NotificationSubscriptionEvent[] = ['NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED']

/** The digest periods offered, in hours: from an hour to a week. */
export const PERIOD_CHOICES = [1, 2, 4, 8, 12, 24, 48, 168]

/** The i18n key suffix of an event: ENTRY_ADDED → entryAdded. */
export function eventKey (event: NotificationSubscriptionEvent): string {
  const raw = event.replace('NOTIFICATION_SUBSCRIPTION_EVENT_', '').toLowerCase()
  return raw.replace(/_(\w)/g, (_, c: string) => c.toUpperCase())
}

/** A period as words: hours below a day, then days, a week of 168 hours. */
export function periodParts (hours: number): { unit: 'hours' | 'days' | 'week', n: number } {
  if (hours === 168) {
    return { unit: 'week', n: 1 }
  }
  if (hours >= 24 && hours % 24 === 0) {
    return { unit: 'days', n: hours / 24 }
  }
  return { unit: 'hours', n: hours }
}

/** Whether the hour of the digest matters as a time of day (whole days). */
export function sendsAtHour (hours: number): boolean {
  return hours % 24 === 0
}

/** The events in display order, without repeats. */
export function orderedEvents (events: NotificationSubscriptionEvent[]): NotificationSubscriptionEvent[] {
  return TYPE_EVENTS.filter(e => events.includes(e))
}

/** The case page of a case subscription, by its stable reference when it has one. */
export function subscriptionLink (s: NotificationSubscription): string | undefined {
  if (!s.caseId) {
    return undefined
  }
  const ns = s.caseBusinessRefNamespace ?? ''
  const ref = s.caseBusinessRef ?? ''
  if (ns && ref) {
    return `/cases/ref/${encodeURIComponent(ns)}/${encodeURIComponent(ref)}`
  }
  return `/cases/${encodeURIComponent(s.caseId)}`
}
