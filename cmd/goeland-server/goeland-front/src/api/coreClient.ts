import type { AuditEvent, BatchGetUsersResponse, GetCurrentUserResponse, ListRelationshipsResponse, LookupSubjectsResponse, RegisterUserResponse, RelationshipGroup, RelationshipType, SearchSubjectsParams, SearchSubjectsResponse, SearchUsersResponse, SubjectKind, SubjectRef, SubjectRelationship, SubjectSearchGroup, SummarizeRelationshipsResponse, User } from './types'
/**
 * CoreService REST calls: relationship types, relationships, audit, subjects.
 */
import { apiFetch } from './client'

export async function listRelationshipTypes (
  opts: { onlyActive?: boolean, sourceKind?: SubjectKind, targetKind?: SubjectKind } = {},
): Promise<RelationshipType[]> {
  const res = await apiFetch<{ relationshipTypes?: RelationshipType[] }>('/api/relationship-types', {
    query: {
      onlyActive: opts.onlyActive,
      sourceKind: opts.sourceKind,
      targetKind: opts.targetKind,
    },
  })
  return res.relationshipTypes ?? []
}

/**
 * One page of the relationships of a subject (GLD-053), outgoing or incoming,
 * or both in one sorted list (GLD-056); orderBy is "<field>" or "<field> desc".
 */
export function listRelationshipsPage (
  subjectId: string,
  opts: RelationshipPageQuery,
): Promise<ListRelationshipsResponse> {
  return apiFetch<ListRelationshipsResponse>(`/api/subjects/${encodeURIComponent(subjectId)}/relationships`, {
    query: {
      outgoing: opts.outgoing,
      bothDirections: opts.bothDirections,
      relationshipTypeCode: opts.relationshipTypeCode,
      orderBy: opts.orderBy,
      pageSize: opts.pageSize,
      pageToken: opts.pageToken,
      includeDetails: opts.includeDetails || undefined,
      otherCaseStatus: opts.otherCaseStatus || undefined,
      otherTypeCode: opts.otherTypeCode || undefined,
      otherYearFrom: opts.otherYearFrom || undefined,
      otherYearTo: opts.otherYearTo || undefined,
      otherQuery: opts.otherQuery || undefined,
    },
  })
}

/** A page of a subject's relationships, optionally filtered on the other end (GLD-063). */
export interface RelationshipPageQuery {
  outgoing?: boolean
  bothDirections?: boolean
  relationshipTypeCode?: string
  orderBy?: string
  pageSize?: number
  pageToken?: string
  /** Fill otherDetail (type, case state, date) on each edge. */
  includeDetails?: boolean
  /** Keep the edges whose other end is a case 'open' (not closed) or 'closed'. */
  otherCaseStatus?: '' | 'open' | 'closed'
  /** Keep the edges whose other end has this case or document type. */
  otherTypeCode?: string
  /** Bound the year of a case's opening or a document's official date (0: unbounded). */
  otherYearFrom?: number
  otherYearTo?: number
  /** Keep the edges whose other end's label or business reference contains this text. */
  otherQuery?: string
}

/** A subject's relationship groups (type and direction) as the caller sees them, counted (GLD-063). */
export async function summarizeRelationships (subjectId: string): Promise<RelationshipGroup[]> {
  const res = await apiFetch<SummarizeRelationshipsResponse>(`/api/subjects/${encodeURIComponent(subjectId)}/relationship-summary`)
  return res.groups ?? []
}

/** Every relationship of one type and direction (for short lists such as the members of a unit). */
export async function listAllRelationships (
  subjectId: string,
  opts: { outgoing: boolean, relationshipTypeCode: string },
): Promise<SubjectRelationship[]> {
  const all: SubjectRelationship[] = []
  let pageToken: string | undefined
  do {
    const res = await listRelationshipsPage(subjectId, { ...opts, pageSize: 200, pageToken })
    all.push(...(res.relationships ?? []))
    pageToken = res.nextPageToken || undefined
  } while (pageToken)
  return all
}

export async function listAuditEvents (subjectId: string, pageSize = 50): Promise<AuditEvent[]> {
  const res = await apiFetch<{ events?: AuditEvent[] }>(
    `/api/subjects/${encodeURIComponent(subjectId)}/audit`,
    { query: { pageSize } },
  )
  return res.events ?? []
}

export async function linkSubjects (
  sourceSubjectId: string,
  targetSubjectId: string,
  relationshipTypeCode: string,
  roleDetail?: string,
): Promise<SubjectRelationship> {
  const res = await apiFetch<{ relationship?: SubjectRelationship }>('/api/relationships', {
    method: 'POST',
    body: { sourceSubjectId, targetSubjectId, relationshipTypeCode, roleDetail },
  })
  return res.relationship as SubjectRelationship
}

export function unlinkSubjects (relationshipId: string, reason: string): Promise<unknown> {
  return apiFetch(`/api/relationships/${encodeURIComponent(relationshipId)}`, {
    method: 'DELETE',
    query: { reason },
  })
}

/** Ends an open relationship (business end of validity); validTo defaults to now server-side. */
export async function endRelationship (
  relationshipId: string,
  reason: string,
  validTo?: string,
): Promise<SubjectRelationship> {
  const res = await apiFetch<{ relationship?: SubjectRelationship }>(
    `/api/relationships/${encodeURIComponent(relationshipId)}/end`,
    { method: 'POST', body: { reason, validTo } },
  )
  return res.relationship as SubjectRelationship
}

/** The authenticated caller: recorded profile, admin flag and scopes. */
export function getCurrentUser (): Promise<GetCurrentUserResponse> {
  return apiFetch<GetCurrentUserResponse>('/api/me')
}

/** Internal users whose name or e-mail contains query, by name. */
export async function searchUsers (query: string, pageSize = 20, signal?: AbortSignal): Promise<User[]> {
  const res = await apiFetch<SearchUsersResponse>('/api/users/search', { query: { query, pageSize }, signal })
  return res.users ?? []
}

/** Pre-registers an employee before their first sign-in (administrators, GLD-093). */
export async function registerUser (input: { userId: string, displayName: string, email?: string, reason: string }): Promise<User> {
  const res = await apiFetch<RegisterUserResponse>('/api/users', { method: 'POST', body: input })
  return res.user as User
}

/** The global search: per kind, the best subjects matching params.query and their count. */
export async function searchSubjects (params: SearchSubjectsParams, signal?: AbortSignal): Promise<SubjectSearchGroup[]> {
  const res = await apiFetch<SearchSubjectsResponse>('/api/subjects:search', { query: { ...params }, signal })
  return res.groups ?? []
}

/**
 * The subjects carrying exactly a business reference in a namespace, only those
 * the caller may read (GLD-100); a namespaced reference matches at most one.
 */
export async function lookupSubjects (params: { businessRef: string, namespace: string, kind?: SubjectKind }): Promise<SubjectRef[]> {
  const res = await apiFetch<LookupSubjectsResponse>('/api/subjects:lookup', { query: { ...params } })
  return res.subjectRefs ?? []
}

/** Resolves operator ids (createdBy, actorUserId, ...) to users; unknown ids are absent. */
export async function batchGetUsers (userIds: string[]): Promise<User[]> {
  const res = await apiFetch<BatchGetUsersResponse>('/api/users:batchGet', { query: { userIds } })
  return res.users ?? []
}
