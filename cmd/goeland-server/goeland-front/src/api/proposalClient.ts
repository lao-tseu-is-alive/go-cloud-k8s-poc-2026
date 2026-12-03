import type { AcceptProposalRequest, ListProposalsResponse, Proposal, ProposalDecisionResponse } from './types'
/**
 * ProposalService REST calls (GLD-030): the proposals an agent made, which a
 * person accepts (possibly edited) or rejects. Proposing is the agent's alone
 * (the MCP endpoint), so the SPA only reads and decides.
 */
import { apiFetch } from './client'

const proposalPath = (id: string) => `/api/proposals/${encodeURIComponent(id)}`

/** The proposals of a case, newest first; pending ones only on demand. */
export async function listCaseProposals (caseId: string, pendingOnly = false): Promise<Proposal[]> {
  const res = await apiFetch<ListProposalsResponse>(`/api/cases/${encodeURIComponent(caseId)}/proposals`, { query: { pendingOnly } })
  return res.proposals ?? []
}

/** The pending proposals made for the caller, across cases. */
export async function listMyProposals (): Promise<Proposal[]> {
  const res = await apiFetch<ListProposalsResponse>('/api/proposals/mine')
  return res.proposals ?? []
}

/** Runs the proposal's action as the caller, with applied when it was edited. */
export async function acceptProposal (id: string, req: AcceptProposalRequest = {}): Promise<Proposal> {
  const res = await apiFetch<ProposalDecisionResponse>(`${proposalPath(id)}/accept`, { method: 'POST', body: req })
  return res.proposal as Proposal
}

/** Refuses the proposal; a reason is required. */
export async function rejectProposal (id: string, reason: string): Promise<Proposal> {
  const res = await apiFetch<ProposalDecisionResponse>(`${proposalPath(id)}/reject`, { method: 'POST', body: { reason } })
  return res.proposal as Proposal
}
