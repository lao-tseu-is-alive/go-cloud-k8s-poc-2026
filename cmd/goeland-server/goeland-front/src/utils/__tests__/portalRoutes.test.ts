import { describe, expect, it } from 'vitest'
import { isPortalPath, PORTAL_HOME, portalRedirect, portalStepKeys, STAFF_HOME } from '../portalRoutes'

describe('portalRedirect', () => {
  it('keeps a citizen on the portal', () => {
    expect(portalRedirect('/cases/42', true)).toBe(PORTAL_HOME)
    expect(portalRedirect('/home', true)).toBe(PORTAL_HOME)
    expect(portalRedirect('/portail/demandes/1', true)).toBeUndefined()
  })

  it('keeps an employee off the portal', () => {
    expect(portalRedirect('/portail', false)).toBe(STAFF_HOME)
    expect(portalRedirect('/portail/demandes/1', false)).toBe(STAFF_HOME)
    expect(portalRedirect('/cases/42', false)).toBeUndefined()
  })

  it('does not mistake a look-alike path', () => {
    expect(isPortalPath('/portails')).toBe(false)
  })
})

describe('portalStepKeys', () => {
  it('names the registration, a reopening and the closings', () => {
    expect(portalStepKeys(['CASE_STATUS_OPEN', 'CASE_STATUS_CLOSED', 'CASE_STATUS_OPEN', 'CASE_STATUS_CLOSED']))
      .toEqual(['received', 'closed', 'reopened', 'closed'])
  })

  it('names a suspension and its resumption', () => {
    expect(portalStepKeys(['CASE_STATUS_OPEN', 'CASE_STATUS_IN_PROGRESS', 'CASE_STATUS_SUSPENDED', 'CASE_STATUS_IN_PROGRESS']))
      .toEqual(['received', 'inProgress', 'suspended', 'resumed'])
  })
})
