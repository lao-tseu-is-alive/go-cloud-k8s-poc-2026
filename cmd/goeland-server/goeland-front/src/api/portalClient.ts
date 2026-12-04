import type {
  CreatePortalAccountRequest,
  ListPortalAccountsResponse,
  ListRequesterSharesResponse,
  PortalAccount,
  PortalAccountResponse,
  RequesterShare,
  ShareWithRequesterRequest,
  ShareWithRequesterResponse,
} from './types'
/**
 * PortalStaffService REST calls (GLD-086): what employees share with the
 * requester of a case, and the citizens' portal accounts (administrators).
 */
import { apiFetch } from './client'

const sharesPath = (caseId: string) => `/api/cases/${encodeURIComponent(caseId)}/requester-shares`

/** What was shared with the requester of a case, and whether a requester has a portal account. */
export async function listRequesterShares (caseId: string): Promise<ListRequesterSharesResponse> {
  return apiFetch<ListRequesterSharesResponse>(sharesPath(caseId))
}

/** Shares one validated entry or one document version with the requester; a share is never withdrawn. */
export async function shareWithRequester (caseId: string, target: ShareWithRequesterRequest): Promise<RequesterShare> {
  const res = await apiFetch<ShareWithRequesterResponse>(sharesPath(caseId), { method: 'POST', body: target })
  return res.share as RequesterShare
}

/** The portal accounts of a person actor, disabled ones included. */
export async function listPortalAccounts (actorId: string): Promise<PortalAccount[]> {
  const res = await apiFetch<ListPortalAccountsResponse>(`/api/actors/${encodeURIComponent(actorId)}/portal-accounts`)
  return res.accounts ?? []
}

/** Maps a citizen's sign-in id to a person actor. */
export async function createPortalAccount (req: CreatePortalAccountRequest): Promise<PortalAccount> {
  const res = await apiFetch<PortalAccountResponse>('/api/portal-accounts', { method: 'POST', body: req })
  return res.account as PortalAccount
}

/** Disables a portal account, with a reason. */
export async function disablePortalAccount (id: string, reason: string): Promise<PortalAccount> {
  const res = await apiFetch<PortalAccountResponse>(`/api/portal-accounts/${encodeURIComponent(id)}/disable`, { method: 'POST', body: { reason } })
  return res.account as PortalAccount
}
