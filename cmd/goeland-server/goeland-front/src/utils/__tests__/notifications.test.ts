import { describe, expect, it } from 'vitest'
import { categoryKey, notificationCase, notificationIcon, notificationLink } from '../notifications'

describe('notificationLink', () => {
  const n = { id: 'n1', caseId: 'c-1', caseBusinessRef: '2026-000087', caseBusinessRefNamespace: 'OPC' }

  it('names the case by its reference, for each side', () => {
    expect(notificationLink(n, false)).toBe('/cases/ref/OPC/2026-000087')
    expect(notificationLink(n, true)).toBe('/portail/demandes/ref/OPC/2026-000087')
  })

  it('falls back to the id without a reference, and escapes', () => {
    expect(notificationLink({ id: 'n2', caseId: 'c-2' }, true)).toBe('/portail/demandes/c-2')
    expect(notificationLink({ id: 'n3', caseBusinessRef: 'x/y', caseBusinessRefNamespace: 'A B' }, false)).toBe('/cases/ref/A%20B/x%2Fy')
    expect(notificationLink({ id: 'n4' }, false)).toBeUndefined()
  })
})

describe('notification display', () => {
  it('names the case with its reference and title', () => {
    expect(notificationCase({ id: 'n', caseBusinessRef: '1', caseBusinessRefNamespace: 'OPC', caseTitle: 'Banc' })).toBe('OPC 1 — Banc')
    expect(notificationCase({ id: 'n', caseTitle: 'Banc' })).toBe('Banc')
  })

  it('has an icon and a key per category', () => {
    expect(notificationIcon('NOTIFICATION_CATEGORY_SHARE')).toBe('mdi-share-variant-outline')
    expect(notificationIcon(undefined)).toBe('mdi-bell-outline')
    expect(categoryKey('NOTIFICATION_CATEGORY_CITIZEN_ANSWER')).toBe('citizenAnswer')
    expect(categoryKey('NOTIFICATION_CATEGORY_TASK_MINE')).toBe('taskMine')
  })
})
