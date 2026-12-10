import type {
  ListFailedNotificationsResponse,
  ListNotificationsResponse,
  MarkNotificationsReadRequest,
  MarkNotificationsReadResponse,
  NotificationPreference,
  NotificationPreferencesResponse,
} from './types'
/**
 * Notifications (GLD-102): an employee's (NotificationService) and a
 * citizen's (PortalService) take the same calls under their own paths, the
 * citizen's never reaching the employees' API.
 */
import { apiFetch } from './client'

/** The calls of one side: the employees' or the citizen portal's. */
export interface NotificationApi {
  list: (opts?: { pageSize?: number, pageToken?: string, unreadOnly?: boolean }) => Promise<ListNotificationsResponse>
  markRead: (target: MarkNotificationsReadRequest) => Promise<number>
  preferences: () => Promise<NotificationPreference[]>
  updatePreferences: (preferences: NotificationPreference[]) => Promise<NotificationPreference[]>
}

/** The notification calls of a citizen (portal) or of an employee. */
export function notificationApi (citizen: boolean): NotificationApi {
  const base = citizen ? '/api/portal' : '/api'
  return {
    list: opts => apiFetch<ListNotificationsResponse>(`${base}/notifications`, {
      query: { pageSize: opts?.pageSize, pageToken: opts?.pageToken, unreadOnly: opts?.unreadOnly || undefined },
    }),
    markRead: async target => {
      const res = await apiFetch<MarkNotificationsReadResponse>(`${base}/notifications:read`, { method: 'POST', body: target })
      return res.unreadCount ?? 0
    },
    preferences: async () => {
      const res = await apiFetch<NotificationPreferencesResponse>(`${base}/notification-preferences`)
      return res.preferences ?? []
    },
    updatePreferences: async preferences => {
      const res = await apiFetch<NotificationPreferencesResponse>(`${base}/notification-preferences`, { method: 'PATCH', body: { preferences } })
      return res.preferences ?? []
    },
  }
}

/** The notifications whose mail was given up, administrators only. */
export function listFailedNotifications (pageToken?: string): Promise<ListFailedNotificationsResponse> {
  return apiFetch<ListFailedNotificationsResponse>('/api/notifications/failed', { query: { pageSize: 50, pageToken } })
}
