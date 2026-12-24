/** The main navigation of the app bar and of the mobile drawer (one list, both places). */
export interface NavItem {
  to: string
  icon: string
  /** i18n key of the label. */
  label: string
  /** Shown to administrators only. */
  admin?: boolean
  /** Shown to records managers and administrators only. */
  records?: boolean
  /** Shown to template managers and administrators only. */
  templates?: boolean
  /** A main module: keeps its label on a large screen where the others show their icon only. */
  primary?: boolean
}

export const NAV_ITEMS: readonly NavItem[] = [
  { to: '/home', icon: 'mdi-view-dashboard-outline', label: 'nav.home', primary: true },
  { to: '/cases', icon: 'mdi-briefcase-outline', label: 'nav.cases', primary: true },
  { to: '/documents', icon: 'mdi-file-document-multiple', label: 'nav.documents', primary: true },
  { to: '/things', icon: 'mdi-map-marker-outline', label: 'nav.things', primary: true },
  { to: '/actors', icon: 'mdi-account-multiple', label: 'nav.actors', primary: true },
  { to: '/org-units', icon: 'mdi-sitemap-outline', label: 'nav.orgUnits' },
  // Security groups are a rights mechanism administrators manage (GLD-090, GLD-093).
  { to: '/groups', icon: 'mdi-account-group-outline', label: 'nav.groups', admin: true },
  { to: '/retention', icon: 'mdi-archive-clock-outline', label: 'nav.retention', records: true },
  { to: '/letter-templates', icon: 'mdi-file-word-outline', label: 'nav.letterTemplates', templates: true },
  { to: '/admin', icon: 'mdi-cog-outline', label: 'nav.admin', admin: true },
]

/** The entries a user sees: the administration only for administrators, the retention for records managers, the letter templates for their managers. */
export function navItemsFor (isAdmin: boolean, isRecordsManager = false, isTemplateManager = false): NavItem[] {
  return NAV_ITEMS.filter(item => (!item.admin || isAdmin) && (!item.records || isRecordsManager) && (!item.templates || isTemplateManager))
}
