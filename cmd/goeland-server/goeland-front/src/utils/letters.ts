/** Helpers of the letters produced from a template (GLD-120). */
import type { LetterField, LetterNotice } from '@/api/types'

/** The MIME type of a Word document (DOCX), the only one converted to PDF. */
export const MIME_DOCX = 'application/vnd.openxmlformats-officedocument.wordprocessingml.document'

/** A file name with its extension, added when the title does not end with it. */
export function fileNameWith (title: string, extension: string): string {
  const name = title.trim() || 'document'
  return name.toLowerCase().endsWith(`.${extension}`) ? name : `${name}.${extension}`
}

/** The label of a field, or its code when the catalogue does not hold it. */
export function fieldLabel (code: string, fields: readonly LetterField[]): string {
  return fields.find(f => f.code === code)?.label || code
}

/**
 * The labels of the required values a case lacks, from the refusal of the
 * server, which names each field by its code in parentheses
 * (internal/lettertemplate/fill.go); empty for any other refusal.
 */
export function missingFieldLabels (message: string, fields: readonly LetterField[]): string[] {
  const labels = [...message.matchAll(/\(([a-z]+(?:\[\])?\.[a-z_]+)\)/g)].map(m => fieldLabel(m[1] ?? '', fields))
  return [...new Set(labels)]
}

/** The labels of the fields a kind of notice concerns. */
export function noticeLabels (notices: readonly LetterNotice[], kind: LetterNotice['kind'], fields: readonly LetterField[]): string[] {
  return [...new Set(notices.filter(n => n.kind === kind).map(n => fieldLabel(n.fieldCode ?? '', fields)))]
}
