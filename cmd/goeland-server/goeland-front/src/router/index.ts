/**
 * router/index.ts — case, document, actor, thing and org unit routes for the Goéland POC, and the citizen portal.
 */
import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { portalRedirect } from '@/utils/portalRoutes'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', redirect: '/home' },
    {
      path: '/home',
      name: 'home',
      component: () => import('@/pages/DashboardPage.vue'),
    },
    {
      path: '/search',
      name: 'search',
      component: () => import('@/pages/SearchResultsPage.vue'),
    },
    {
      path: '/things',
      name: 'things',
      component: () => import('@/pages/things/ThingListPage.vue'),
    },
    {
      path: '/things/new',
      name: 'thing-create',
      component: () => import('@/pages/things/ThingCreatePage.vue'),
    },
    {
      path: '/things/:id',
      name: 'thing-detail',
      component: () => import('@/pages/things/ThingDetailPage.vue'),
    },
    {
      path: '/org-units',
      name: 'org-units',
      component: () => import('@/pages/orgunits/OrgUnitTreePage.vue'),
    },
    {
      path: '/org-units/:id',
      name: 'org-unit-detail',
      component: () => import('@/pages/orgunits/OrgUnitDetailPage.vue'),
    },
    {
      path: '/groups',
      name: 'groups',
      component: () => import('@/pages/groups/GroupListPage.vue'),
    },
    {
      path: '/groups/:id',
      name: 'group-detail',
      component: () => import('@/pages/groups/GroupDetailPage.vue'),
    },
    // « Mes tâches » became a tab of « Mon tableau de bord » (GLD-088): old links keep working.
    { path: '/tasks/mine', redirect: { path: '/home', query: { tab: 'tasks' } } },
    {
      // One's subscriptions and digest (GLD-111), linked from every digest mail
      // (internal/notification SubscriptionsPath).
      path: '/subscriptions',
      name: 'subscriptions',
      component: () => import('@/pages/notifications/SubscriptionsPage.vue'),
    },
    {
      path: '/retention',
      name: 'retention',
      component: () => import('@/pages/retention/RetentionDuePage.vue'),
    },
    {
      path: '/retention/bordereaux/:id',
      name: 'retention-bordereau',
      component: () => import('@/pages/retention/BordereauDetailPage.vue'),
    },
    {
      path: '/letter-templates',
      name: 'letter-templates',
      component: () => import('@/pages/letters/LetterTemplateListPage.vue'),
    },
    {
      path: '/letter-templates/new',
      name: 'letter-template-create',
      component: () => import('@/pages/letters/LetterTemplatePage.vue'),
    },
    {
      path: '/letter-templates/:id',
      name: 'letter-template-detail',
      component: () => import('@/pages/letters/LetterTemplatePage.vue'),
    },
    {
      path: '/admin',
      name: 'admin',
      component: () => import('@/pages/admin/AdminPage.vue'),
    },
    {
      path: '/admin/users/:id',
      name: 'admin-user',
      component: () => import('@/pages/admin/UserAdminPage.vue'),
    },
    {
      path: '/documents',
      name: 'documents',
      component: () => import('@/pages/documents/DocumentListPage.vue'),
    },
    {
      path: '/documents/new',
      name: 'document-create',
      component: () => import('@/pages/documents/DocumentCreatePage.vue'),
    },
    {
      path: '/documents/:id',
      name: 'document-detail',
      component: () => import('@/pages/documents/DocumentDetailPage.vue'),
    },
    {
      path: '/cases',
      name: 'cases',
      component: () => import('@/pages/cases/CaseListPage.vue'),
    },
    {
      path: '/cases/new',
      name: 'case-create',
      component: () => import('@/pages/cases/CaseCreatePage.vue'),
    },
    {
      // A stable address by business reference (GLD-100): OPC/2026-000087
      // resolves to the case the caller may read, whatever its id.
      path: '/cases/ref/:namespace/:ref',
      name: 'case-by-ref',
      component: () => import('@/pages/cases/CaseRefPage.vue'),
    },
    {
      path: '/cases/:id',
      name: 'case-detail',
      component: () => import('@/pages/cases/CaseDetailPage.vue'),
    },
    {
      path: '/actors',
      name: 'actors',
      component: () => import('@/pages/actors/ActorListPage.vue'),
    },
    {
      path: '/actors/new',
      name: 'actor-create',
      component: () => import('@/pages/actors/ActorCreatePage.vue'),
    },
    {
      path: '/actors/:id',
      name: 'actor-detail',
      component: () => import('@/pages/actors/ActorDetailPage.vue'),
    },
    // The citizen portal (GLD-086): its own pages, for citizens only.
    {
      path: '/portail',
      name: 'portal',
      component: () => import('@/pages/portal/PortalRequestsPage.vue'),
    },
    {
      path: '/portail/nouvelle-demande',
      name: 'portal-new-request',
      component: () => import('@/pages/portal/PortalNewRequestPage.vue'),
    },
    {
      // The stable address of a request by its reference (GLD-102), the link
      // of the notification e-mails: it survives the demo's nightly reset.
      path: '/portail/demandes/ref/:namespace/:ref',
      name: 'portal-request-by-ref',
      component: () => import('@/pages/portal/PortalRequestRefPage.vue'),
    },
    {
      path: '/portail/demandes/:caseId',
      name: 'portal-request',
      component: () => import('@/pages/portal/PortalRequestPage.vue'),
    },
  ],
})

// A citizen stays on the portal, an employee off it (App.vue applies the same
// rule when someone signs in on the page they are on).
router.beforeEach(to => {
  const auth = useAuthStore()
  return auth.isAuthenticated ? portalRedirect(to.path, auth.isCitizen) ?? true : true
})

export default router
