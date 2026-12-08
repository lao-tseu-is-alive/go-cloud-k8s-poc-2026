import type {
  AnswerMyRequestRequest,
  FileRequestRequest,
  GetPortalProfileResponse,
  ListMyRequestsResponse,
  ListPortalCaseTypesResponse,
  PortalCaseType,
  PortalDocument,
  PortalProfile,
  PortalRequest,
  PortalRequestDetail,
  PortalRequestDetailResponse,
  PortalUploadResult,
  WithdrawMyRequestRequest,
} from './types'
/**
 * PortalService REST calls (GLD-086): the citizen's own view of its requests.
 * A separate API from the employees' one; a citizen's token reaches nothing else.
 */
import { apiFetch, downloadAs } from './client'

const requestPath = (caseId: string) => `/api/portal/requests/${encodeURIComponent(caseId)}`

/** The signed-in citizen; refused to an employee's token. */
export async function getPortalProfile (): Promise<PortalProfile | null> {
  const res = await apiFetch<GetPortalProfileResponse>('/api/portal/me')
  return res.profile ?? null
}

/** The citizen's requests, most recent first. */
export async function listMyRequests (): Promise<PortalRequest[]> {
  const res = await apiFetch<ListMyRequestsResponse>('/api/portal/requests')
  return res.requests ?? []
}

/** One of the citizen's requests, with what was shared with it. */
export async function getMyRequest (caseId: string): Promise<PortalRequestDetail> {
  const res = await apiFetch<PortalRequestDetailResponse>(requestPath(caseId))
  return res.detail ?? {}
}

/** Answers a request for more information; returns the request as it now stands. */
export async function answerMyRequest (caseId: string, req: AnswerMyRequestRequest): Promise<PortalRequestDetail> {
  const res = await apiFetch<PortalRequestDetailResponse>(`${requestPath(caseId)}/answers`, { method: 'POST', body: req })
  return res.detail ?? {}
}

/** The kinds of request the citizen may file (GLD-101), in the server's order. */
export async function listPortalCaseTypes (): Promise<PortalCaseType[]> {
  const res = await apiFetch<ListPortalCaseTypesResponse>('/api/portal/case-types')
  return res.caseTypes ?? []
}

/** Files a new request; returns it with its filing and acknowledgement. */
export async function fileRequest (req: FileRequestRequest): Promise<PortalRequestDetail> {
  const res = await apiFetch<PortalRequestDetailResponse>('/api/portal/requests', { method: 'POST', body: req })
  return res.detail ?? {}
}

/** Withdraws a request no employee took in charge yet; returns it closed. */
export async function withdrawMyRequest (caseId: string, req: WithdrawMyRequestRequest): Promise<PortalRequestDetail> {
  const res = await apiFetch<PortalRequestDetailResponse>(`${requestPath(caseId)}/withdraw`, { method: 'POST', body: req })
  return res.detail ?? {}
}

/** Uploads a file of an answer or a filing; its content blob id goes into the answer's attachments. */
export function uploadPortalFile (file: File): Promise<PortalUploadResult> {
  const form = new FormData()
  form.append('file', file)
  return apiFetch<PortalUploadResult>('/api/portal/uploads', { method: 'POST', formData: form })
}

/** Saves a document version shared with the citizen. */
export function downloadPortalDocument (doc: PortalDocument): Promise<void> {
  return downloadAs(`/api/portal/documents/${encodeURIComponent(doc.versionId)}/content`, doc.filename || 'document')
}
