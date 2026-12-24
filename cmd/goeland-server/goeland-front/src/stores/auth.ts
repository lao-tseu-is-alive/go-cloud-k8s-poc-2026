import type { DemoConfig, DemoUser, FrontendConfig, PortalProfile, TokenResponse, TokenUser, User } from '@/api/types'
import type { MapSourceId } from '@/utils/mapSources'
/**
 * Authentication store (setup style).
 *
 * Bootstraps from GET /config, then supports three modes :
 *   - dev:  a static token is entered manually for local hacking.
 *   - jwt:  short-lived JWTs are minted silently from the SSO session cookie
 *           at ${authBaseUrl}/auth/token and re-minted before expiry.
 *   - demo: the synthetic demo (GLD-085); the visitor picks a demo user, whose
 *           public token the server lists in /config, or a demo citizen, who
 *           sees the citizen portal only (GLD-086).
 *
 * The token is kept in memory only (never localStorage) and mirrored into the
 * REST client via setAuthToken so every apiFetch carries it. In demo mode only,
 * the browser remembers which demo user was picked (its key, never a token:
 * the demo tokens are public anyway), so a reload or a new tab keeps it.
 */
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { getPortalProfile } from '@/api/citizenPortalClient'
import { ApiError, setAuthToken } from '@/api/client'
import { getCurrentUser } from '@/api/coreClient'
import { useUsersStore } from '@/stores/users'

// demo mode: where the browser remembers the picked demo user's key.
const DEMO_USER_KEY = 'goeland.demoUser'

// Browser storage may be blocked (private window, policies): the demo then
// simply asks again after a reload.
function rememberDemoUser (key: string | null): void {
  try {
    if (key) {
      localStorage.setItem(DEMO_USER_KEY, key)
    } else {
      localStorage.removeItem(DEMO_USER_KEY)
    }
  } catch {
    // storage unavailable
  }
}

function rememberedDemoUser (): string | null {
  try {
    return localStorage.getItem(DEMO_USER_KEY)
  } catch {
    return null
  }
}

export const useAuthStore = defineStore('auth', () => {
  const mode = ref<'dev' | 'jwt' | 'demo'>('jwt')
  // demo mode: the generated demo and the users one may sign in as.
  const demo = ref<DemoConfig | null>(null)
  const authBaseUrl = ref('')
  // Whether this server lets an elimination run (GOELAND_DISPOSAL_ENABLED); off, it is only simulated.
  const disposalEnabled = ref(false)
  // Whether the server mails the notifications (GLD-102); otherwise their preferences are moot.
  const notificationEmail = ref(false)
  // Whether the server converts Word documents to PDF (GOELAND_GOTENBERG_URL, GLD-119).
  const pdfConversion = ref(false)
  // The base map of the object pages (GOELAND_MAP_SOURCE, GLD-080); Lausanne when the server does not say.
  const mapSource = ref<MapSourceId>('lausanne')
  const token = ref('')
  const user = ref<TokenUser | null>(null)
  const ready = ref(false)
  const error = ref('')
  // The caller as the Goéland server records it (GET /api/me), with its scopes.
  const me = ref<User | null>(null)
  const scopes = ref<string[]>([])
  // A citizen signed in to the portal (GLD-086): never an employee, it sees /portail only.
  const citizen = ref<PortalProfile | null>(null)
  let remintTimer: ReturnType<typeof setTimeout> | null = null

  const isAuthenticated = computed(() => token.value !== '')
  const isCitizen = computed(() => citizen.value !== null)
  const displayName = computed(() =>
    citizen.value?.displayName || me.value?.displayName || user.value?.name || user.value?.email || me.value?.email || '')
  const isAdmin = computed(() => !!me.value?.isAdmin || scopes.value.includes('goeland:admin'))
  /** Prepares the letter templates (GLD-120); administrators too. */
  const isTemplateManager = computed(() => isAdmin.value || scopes.value.includes('goeland:templates'))
  /** The records manager (archivist) follows the retention of the cases (GLD-032); administrators too. */
  const isRecordsManager = computed(() => isAdmin.value || scopes.value.includes('goeland:records'))

  /**
   * Loads the caller from the server. Returns false only when the server
   * rejects the token (401); other failures keep the session.
   */
  async function loadMe (): Promise<boolean> {
    try {
      const res = await getCurrentUser()
      me.value = res.user ?? null
      scopes.value = res.scopes ?? []
      useUsersStore().remember(res.user)
      return true
    } catch (error_) {
      return !(error_ instanceof ApiError && error_.status === 401)
    }
  }

  function setToken (newToken: string, newUser: TokenUser | null): void {
    token.value = newToken
    user.value = newUser
    setAuthToken(newToken)
  }

  function clear (): void {
    token.value = ''
    user.value = null
    me.value = null
    scopes.value = []
    citizen.value = null
    useUsersStore().clear()
    setAuthToken('')
    if (remintTimer) {
      clearTimeout(remintTimer)
      remintTimer = null
    }
  }

  function scheduleRemint (expiresInSeconds: number): void {
    if (remintTimer) {
      clearTimeout(remintTimer)
    }
    // Re-mint at ~80% of the token lifetime, but never after it expires: for
    // short-lived tokens we cap the delay to at least 5s before expiry, and keep
    // a 1s floor so a zero/degenerate lifetime cannot schedule a tight loop.
    const lifetimeMs = Math.max(expiresInSeconds, 0) * 1000
    const delayMs = Math.max(Math.min(lifetimeMs * 0.8, lifetimeMs - 5000), 1000)
    remintTimer = setTimeout(() => {
      void mintToken()
    }, delayMs)
  }

  /** jwt mode: silently mint a JWT from the SSO session cookie. */
  async function mintToken (): Promise<boolean> {
    try {
      const res = await fetch(`${authBaseUrl.value}/auth/token`, { credentials: 'include' })
      if (res.status === 401) {
        clear()
        return false
      }
      if (!res.ok) {
        error.value = `Token mint failed (HTTP ${res.status})`
        return false
      }
      const data = await res.json() as TokenResponse
      setToken(data.token, data.user)
      scheduleRemint(data.expires_in_seconds)
      if (!me.value) {
        void loadMe()
      }
      error.value = ''
      return true
    } catch {
      error.value = `Auth service unreachable at ${authBaseUrl.value}`
      return false
    }
  }

  /** Loads /config and, in jwt mode, attempts a silent token mint. */
  async function bootstrap (): Promise<void> {
    try {
      const res = await fetch('/config')
      if (res.ok) {
        const cfg = await res.json() as FrontendConfig
        mode.value = cfg.authMode === 'dev' || cfg.authMode === 'demo' ? cfg.authMode : 'jwt'
        authBaseUrl.value = cfg.authBaseUrl ?? ''
        disposalEnabled.value = cfg.disposalEnabled === true
        notificationEmail.value = cfg.notificationEmail === true
        pdfConversion.value = cfg.pdfConversion === true
        mapSource.value = cfg.mapSource === 'swisstopo' ? 'swisstopo' : 'lausanne'
        demo.value = cfg.authMode === 'demo' ? cfg.demo ?? null : null
      }
    } catch {
      // assume jwt mode if /config is unreachable
    }
    if (mode.value === 'jwt') {
      await mintToken()
    }
    if (mode.value === 'demo') {
      await resumeDemoUser()
    }
    ready.value = true
  }

  /** dev mode: apply a manually entered static token; false when the server rejects it. */
  async function applyDevToken (rawToken: string): Promise<boolean> {
    const trimmed = rawToken.trim()
    if (!trimmed) {
      return false
    }
    // Verify before adopting it: only the REST client carries the token while
    // /api/me checks it, so a rejected token never flips the app to signed-in.
    setAuthToken(trimmed)
    if (!(await loadMe())) {
      clear()
      return false
    }
    setToken(trimmed, null)
    error.value = ''
    return true
  }

  /** demo mode: sign in as a demo user and remember it (signing out picks another one). */
  async function signInAsDemo (demoUser: DemoUser): Promise<boolean> {
    const ok = await applyDevToken(demoUser.token)
    rememberDemoUser(ok ? demoUser.key : null)
    return ok
  }

  /** demo mode: sign in to the portal as a demo citizen, checked by its profile (GLD-086). */
  async function signInAsCitizen (demoCitizen: DemoUser): Promise<boolean> {
    setAuthToken(demoCitizen.token)
    const profile = await getPortalProfile().catch(() => null)
    if (!profile) {
      clear()
      rememberDemoUser(null)
      return false
    }
    setToken(demoCitizen.token, null)
    citizen.value = profile
    error.value = ''
    rememberDemoUser(demoCitizen.key)
    return true
  }

  /** demo mode: sign in again as the demo user or citizen this browser picked last, if the demo still has it. */
  async function resumeDemoUser (): Promise<void> {
    const key = rememberedDemoUser()
    const demoUser = demo.value?.users.find(u => u.key === key)
    const demoCitizen = demo.value?.citizens?.find(u => u.key === key)
    if (demoUser) {
      await signInAsDemo(demoUser)
    } else if (demoCitizen) {
      await signInAsCitizen(demoCitizen)
    } else if (key) {
      rememberDemoUser(null)
    }
  }

  /** jwt mode: redirect to the external auth service login page. */
  function signIn (): void {
    const redirect = encodeURIComponent(window.location.href)
    window.location.href = `${authBaseUrl.value}/auth/login?redirect_uri=${redirect}`
  }

  async function signOut (): Promise<void> {
    if (mode.value === 'jwt') {
      try {
        await fetch(`${authBaseUrl.value}/auth/logout`, { method: 'POST', credentials: 'include' })
      } catch {
        // ignore network errors on logout
      }
    }
    if (mode.value === 'demo') {
      rememberDemoUser(null)
    }
    clear()
  }

  return {
    mode, demo, authBaseUrl, disposalEnabled, notificationEmail, pdfConversion, mapSource, token, user, me, scopes, citizen, ready, error,
    isAuthenticated, isCitizen, displayName, isAdmin, isRecordsManager, isTemplateManager, loadMe,
    bootstrap, applyDevToken, signInAsDemo, signInAsCitizen, mintToken, signIn, signOut, clear,
  }
})
