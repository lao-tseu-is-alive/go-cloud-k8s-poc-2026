/**
 * Notifications (GLD-102) on screen: where one leads and how it looks. The
 * link names the case by its reference, like the mail's (internal/notification
 * Link): it survives the demo's nightly reset, which changes the ids.
 */
import type { AppNotification, NotificationCategory } from '@/api/types'

/** The page a notification opens, for a citizen or an employee. */
export function notificationLink (n: AppNotification, citizen: boolean): string | undefined {
  const ns = n.caseBusinessRefNamespace ?? ''
  const ref = n.caseBusinessRef ?? ''
  const base = citizen ? '/portail/demandes' : '/cases'
  if (ns && ref) {
    return `${base}/ref/${encodeURIComponent(ns)}/${encodeURIComponent(ref)}`
  }
  return n.caseId ? `${base}/${encodeURIComponent(n.caseId)}` : undefined
}

/** The case as a notification names it: « OPC 2026-000087 — title ». */
export function notificationCase (n: AppNotification): string {
  const ref = [n.caseBusinessRefNamespace, n.caseBusinessRef].filter(Boolean).join(' ')
  return [ref, n.caseTitle].filter(Boolean).join(' — ')
}

const ICONS: Partial<Record<NotificationCategory, string>> = {
  NOTIFICATION_CATEGORY_TASK_MINE: 'mdi-checkbox-marked-circle-outline',
  NOTIFICATION_CATEGORY_TASK_UNIT: 'mdi-account-group-outline',
  NOTIFICATION_CATEGORY_CITIZEN_ANSWER: 'mdi-message-reply-text-outline',
  NOTIFICATION_CATEGORY_SHARE: 'mdi-share-variant-outline',
  NOTIFICATION_CATEGORY_FILED: 'mdi-inbox-arrow-down-outline',
  NOTIFICATION_CATEGORY_SUBSCRIPTION: 'mdi-eye-outline',
}

/** The icon of a category. */
export function notificationIcon (category?: NotificationCategory): string {
  return (category && ICONS[category]) || 'mdi-bell-outline'
}

/** The i18n key suffix of a category: TASK_MINE → taskMine. */
export function categoryKey (category?: NotificationCategory): string {
  const raw = (category ?? 'NOTIFICATION_CATEGORY_UNSPECIFIED').replace('NOTIFICATION_CATEGORY_', '').toLowerCase()
  return raw.replace(/_(\w)/g, (_, c: string) => c.toUpperCase())
}
