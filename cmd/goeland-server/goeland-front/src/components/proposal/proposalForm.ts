import type { Proposal, ProposalContent } from '@/api/types'
import { toRaw } from 'vue'

/**
 * Pure helpers of the proposal panels (GLD-030). The server decides who may
 * accept or reject; these only hide what it would refuse.
 */

export function isPendingProposal (p: Proposal): boolean {
  return p.status === 'PROPOSAL_STATUS_PROPOSED'
}

/**
 * Whether the caller is offered the decision: a timeline draft is decided in
 * the timeline itself; a circulation answer belongs to its recipient; anything
 * else to the person it was made for or a manager of the case.
 */
export function canDecide (p: Proposal, userId: string | undefined, manages: boolean): boolean {
  if (!isPendingProposal(p) || p.kind === 'PROPOSAL_KIND_TIMELINE_ENTRY') {
    return false
  }
  const mine = !!userId && p.proposedFor === userId
  return p.kind === 'PROPOSAL_KIND_CIRCULATION_ANSWER' ? mine : mine || manages
}

/**
 * A deep copy of a content, to edit before accepting. Unwrapped first:
 * structuredClone refuses Vue's reactive proxies (nested values stay raw).
 */
export function copyContent (c?: ProposalContent): ProposalContent {
  return structuredClone(toRaw(c ?? {}))
}

/** A copy of the proposed content, to edit before accepting. */
export function editableContent (p: Proposal): ProposalContent {
  return copyContent(p.proposed)
}

/**
 * The content to send on acceptance: undefined when nothing changed, so the
 * server records the proposal as accepted unchanged.
 */
export function appliedContent (p: Proposal, edited: ProposalContent): ProposalContent | undefined {
  const clean = stripEmpty(edited)
  return JSON.stringify(clean) === JSON.stringify(stripEmpty(p.proposed ?? {})) ? undefined : clean
}

/** The content without empty strings (an emptied optional field is omitted). */
function stripEmpty (c: ProposalContent): ProposalContent {
  return JSON.parse(JSON.stringify(c, (_key, value: unknown) => (value === '' || value === null ? undefined : value))) as ProposalContent
}

/** The agent as recorded: client and version, then the declared model. */
export function agentLabel (p: Proposal): string {
  const client = [p.clientName, p.clientVersion].filter(Boolean).join(' ')
  return [client, p.declaredModel].filter(Boolean).join(' · ') || p.channel || ''
}

export const STATUS_COLORS: Record<string, string> = {
  PROPOSAL_STATUS_PROPOSED: 'info',
  PROPOSAL_STATUS_ACCEPTED: 'success',
  PROPOSAL_STATUS_REJECTED: 'error',
  PROPOSAL_STATUS_EXPIRED: 'grey',
}

export const KIND_ICONS: Record<string, string> = {
  PROPOSAL_KIND_TASK: 'mdi-checkbox-marked-circle-outline',
  PROPOSAL_KIND_RELATIONSHIP: 'mdi-link-plus',
  PROPOSAL_KIND_CIRCULATION_ANSWER: 'mdi-send-outline',
  PROPOSAL_KIND_TIMELINE_ENTRY: 'mdi-comment-text-outline',
}
