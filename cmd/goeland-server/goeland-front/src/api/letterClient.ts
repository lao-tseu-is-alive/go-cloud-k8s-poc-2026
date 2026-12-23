/**
 * Letters produced from the letter templates (GLD-119, GLD-120): the templates
 * of a case type, the letter deposited on a case as a draft document, and the
 * PDF of a Word document, converted on request when the server has a converter.
 */
import type { GenerateLetterResponse, LetterField, LetterTemplate, ListLetterFieldsResponse, ListLetterTemplatesResponse } from './types'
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
