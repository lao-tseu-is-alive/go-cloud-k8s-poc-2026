/**
 * The citizen portal's place in the SPA (GLD-086): a signed-in citizen sees
 * /portail and nothing else, an employee never sees it. The server enforces
 * both sides; this only keeps each visitor on the screens made for it.
 */

/** The citizen's home: its requests. */
export const PORTAL_HOME = '/portail'

/** The employees' home. */
export const STAFF_HOME = '/home'

/** Whether path is a page of the citizen portal. */
export function isPortalPath (path: string): boolean {
  return path === PORTAL_HOME || path.startsWith(`${PORTAL_HOME}/`)
}

/**
 * Where a signed-in visitor heading for path belongs instead, or undefined
 * when path is for it.
 */
export function portalRedirect (path: string, citizen: boolean): string | undefined {
  if (citizen && !isPortalPath(path)) {
    return PORTAL_HOME
  }
  if (!citizen && isPortalPath(path)) {
    return STAFF_HOME
  }
  return undefined
}

/** The status steps of a request as the citizen reads them. */
export type PortalStepKey = 'received' | 'inProgress' | 'suspended' | 'resumed' | 'closed' | 'reopened'

/**
 * Names each status step of a request (in order) from the status it reached
 * and the one before: the first is the registration, OPEN after CLOSED a
 * reopening, a step out of SUSPENDED a resumption.
 */
export function portalStepKeys (statuses: (string | undefined)[]): PortalStepKey[] {
  return statuses.map((status, i) => {
    const before = i > 0 ? statuses[i - 1] : undefined
    if (i === 0) {
      return 'received'
    }
    switch (status) {
      case 'CASE_STATUS_CLOSED': {
        return 'closed'
      }
      case 'CASE_STATUS_SUSPENDED': {
        return 'suspended'
      }
      case 'CASE_STATUS_OPEN': {
        return before === 'CASE_STATUS_CLOSED' ? 'reopened' : 'resumed'
      }
      default: {
        return before === 'CASE_STATUS_SUSPENDED' ? 'resumed' : 'inProgress'
      }
    }
  })
}
