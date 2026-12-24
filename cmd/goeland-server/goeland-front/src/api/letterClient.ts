/**
 * Letter templates (GLD-119, GLD-120): their preparation, the templates of a
 * case type, the letter deposited on a case as a draft document, and the
 * PDF of a Word document, converted on request when the server has a converter.
 */
import type {
  GenerateLetterResponse, GetLetterTemplateResponse, LetterField, LetterOutline, LetterPlacement, LetterPreviewSample, LetterTemplate,
  ListLetterFieldsResponse, ListLetterTemplatesResponse, OutlineLetterResponse, PreviewLetterResponse,
} from './types'
import { MIME_DOCX } from '@/utils/letters'
import { apiFetch, downloadAs } from './client'

/** The templates offered on the cases of a type. */
export async function listLetterTemplates (caseTypeCode: string): Promise<LetterTemplate[]> {
  const res = await apiFetch<ListLetterTemplatesResponse>('/api/letter-templates', { query: { caseTypeCode } })
  return res.templates ?? []
}

/** The fields a letter may hold, with their labels. */
export async function listLetterFields (): Promise<LetterField[]> {
  const res = await apiFetch<ListLetterFieldsResponse>('/api/letter-fields')
  return res.fields ?? []
}

/** Produces a letter on a case; an empty title takes the name of the template. */
export function generateLetter (caseId: string, templateId: string, title: string): Promise<GenerateLetterResponse> {
  return apiFetch<GenerateLetterResponse>(`/api/cases/${encodeURIComponent(caseId)}/letters`, {
    method: 'POST',
    body: { templateId, title: title || undefined },
  })
}

/** Saves the PDF of a Word document, its current version by default. */
export function downloadDocumentPdf (documentId: string, filename: string, versionId?: string): Promise<void> {
  const query = versionId ? `?versionId=${encodeURIComponent(versionId)}` : ''
  return downloadAs(`/api/documents/${encodeURIComponent(documentId)}/pdf${query}`, filename)
}

// --- Preparing the templates (goeland:templates) -----------------------------

/** Where the letter of a template comes from: an upload, or its last version. */
export type LetterSource = { contentBlobId: string } | { templateId: string }

/** Every template, the ones no longer offered included when asked. */
export async function listAllLetterTemplates (includeInactive: boolean): Promise<LetterTemplate[]> {
  const res = await apiFetch<ListLetterTemplatesResponse>('/api/letter-templates', { query: { includeInactive } })
  return res.templates ?? []
}

/** A template with its versions, newest first. */
export function getLetterTemplate (id: string): Promise<GetLetterTemplateResponse> {
  return apiFetch<GetLetterTemplateResponse>(`/api/letter-templates/${encodeURIComponent(id)}`)
}

/** The text of a letter with its positions, and the fields it already holds. */
export async function outlineLetter (source: LetterSource): Promise<LetterOutline> {
  const res = await apiFetch<OutlineLetterResponse>('/api/letter-outlines', { method: 'POST', body: source })
  return res.outline ?? {}
}

/** The letter filled with invented values, as a Word document or a PDF; nothing is stored. */
export async function previewLetter (source: LetterSource, placements: LetterPlacement[], sample: LetterPreviewSample, pdf: boolean): Promise<Blob> {
  const res = await apiFetch<PreviewLetterResponse>('/api/letter-previews', { method: 'POST', body: { ...source, placements, sample, pdf } })
  const bytes = Uint8Array.from(atob(res.content ?? ''), c => c.codePointAt(0) ?? 0)
  return new Blob([bytes], { type: pdf ? 'application/pdf' : MIME_DOCX })
}

export interface NewLetterTemplate {
  name: string
  description: string
  caseTypeCode: string
  contentBlobId: string
  placements: LetterPlacement[]
  reason: string
}

export async function createLetterTemplate (input: NewLetterTemplate): Promise<LetterTemplate | undefined> {
  const res = await apiFetch<{ template?: LetterTemplate }>('/api/letter-templates', { method: 'POST', body: input })
  return res.template
}

export interface NewLetterVersion {
  /** The last version read: another one saved meanwhile is refused. */
  expectedVersionNo: number
  /** A newly uploaded letter; without it, the letter of the last version. */
  contentBlobId?: string
  placements: LetterPlacement[]
  comment: string
}

export async function addLetterTemplateVersion (id: string, input: NewLetterVersion): Promise<LetterTemplate | undefined> {
  const res = await apiFetch<{ template?: LetterTemplate }>(`/api/letter-templates/${encodeURIComponent(id)}/versions`, { method: 'POST', body: input })
  return res.template
}

/** Changes how a template is offered, never its letter. */
export async function updateLetterTemplate (id: string, changes: { name?: string, description?: string, isActive?: boolean }): Promise<LetterTemplate | undefined> {
  const res = await apiFetch<{ template?: LetterTemplate }>(`/api/letter-templates/${encodeURIComponent(id)}`, { method: 'PATCH', body: changes })
  return res.template
}

/** Saves the letter of a version: with its fields, to edit in Word, or as it was uploaded. */
export function downloadLetterVersion (id: string, versionNo: number, filename: string, original = false): Promise<void> {
  return downloadAs(`/api/letter-templates/${encodeURIComponent(id)}/versions/${versionNo}/content${original ? '?source=true' : ''}`, filename)
}
