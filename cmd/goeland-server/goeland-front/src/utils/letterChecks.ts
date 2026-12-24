/**
 * What to read again before saving a letter template (GLD-120): the text left
 * fixed that looks like a value of the case the letter was written for. It
 * would be printed in the letters of every other case. A name standing alone
 * cannot be told from the text around it, so this list never replaces reading.
 */
import type { Letter, Paragraph, Placement, Range } from './letterOutline'
import type { LetterField } from '@/api/types'
import { chars, inParagraph, inSamples, repeatsOf, textIn } from './letterOutline'

/**
 * label: the name of a field left by a removed field; same: a value replaced
 * elsewhere in the letter; row: text repeated on every line of a list; date,
 * email and number: what usually changes from one case to the next; floating:
 * any of them in a floating text box, which cannot hold a field.
 */
export type CheckKind = 'label' | 'same' | 'row' | 'floating' | 'date' | 'email' | 'number'

export interface FixedValue extends Range {
  kind: CheckKind
  text: string
}

/** In French, German (Austrian January included) and English: the letters of a town may use each. */
const MONTHS = [
  'janvier|février|mars|avril|mai|juin|juillet|août|septembre|octobre|novembre|décembre',
  'januar|jänner|februar|märz|april|juni|juli|august|september|oktober|november|dezember',
  'january|february|march|may|june|july|october|december',
].join('|')
const DATE = new RegExp([
  String.raw`\b\d{1,2}[./]\s?\d{1,2}[./]\s?\d{2,4}\b`,
  String.raw`\b\d{1,2}(?:er|st|nd|rd|th|\.)?\s(?:${MONTHS})\s\d{4}\b`,
  String.raw`(?<!\p{L})(?:${MONTHS})\s\d{1,2}(?:st|nd|rd|th)?,?\s\d{4}\b`,
].join('|'), 'giu')
const EMAIL = /[\w.+-]+@[\w-]+(?:\.[\w-]+)+/g
const NUMBER = /\d(?:[\d'’.\-/]*\d)?/g
const HAS_WORD = /[\p{L}\p{N}]/u

/** Digits a number needs to be reported: "2 arbres" is ordinary text. */
const MIN_DIGITS = 3
/** Shorter replaced texts ("de", "12") would be found everywhere. */
const MIN_SAME = 3

const escaped = (s: string) => s.replaceAll(/[$()*+.?[\\\]^{|}]/g, String.raw`\$&`)

/** The occurrences of whole values, whatever their case. */
function wholeValues (values: readonly string[]): RegExp | null {
  if (values.length === 0) {
    return null
  }
  const longestFirst = values.toSorted((a, b) => b.length - a.length).map(v => escaped(v))
  return new RegExp(String.raw`(?<![\p{L}\p{N}])(?:${longestFirst.join('|')})(?![\p{L}\p{N}])`, 'giu')
}

/** The fixed stretches of a paragraph: between its fields and its locked pieces. */
function fixedStretches (paragraph: Paragraph, placements: readonly Placement[]): Range[] {
  const place = { part: paragraph.part, paragraph: paragraph.index }
  const taken = [...placements.filter(p => inParagraph(p, place)), ...paragraph.pieces.filter(x => x.lock)].toSorted((a, b) => a.from - b.from)
  const out: Range[] = []
  let at = 0
  for (const { from, to } of [...taken, { from: paragraph.text.length, to: paragraph.text.length }]) {
    if (from > at) {
      out.push({ ...place, from: at, to: from })
    }
    at = Math.max(at, to)
  }
  return out
}

/** The matches of a pattern in a stretch, as positions of the letter. */
function matches (stretch: Range, text: string, pattern: RegExp, kind: CheckKind): FixedValue[] {
  return [...text.matchAll(pattern)].map(m => {
    const from = stretch.from + chars(text.slice(0, m.index)).length
    return { ...stretch, kind, text: m[0], from, to: from + chars(m[0]).length }
  })
}

/** Text without the spaces around it, as one value. */
function trimmed (stretch: Range, text: string): FixedValue {
  const from = stretch.from + chars(text).length - chars(text.trimStart()).length
  return { ...stretch, kind: 'row', text: text.trim(), from, to: from + chars(text.trim()).length }
}

/** Every value to read again, in reading order; the example rows, removed from the letters, are left out. */
export function fixedValues (letter: Letter, placements: readonly Placement[], fields: readonly LetterField[]): FixedValue[] {
  const labels = fields.map(f => `[${f.label}]`)
  const replaced = placements.map(p => textIn(letter, p).trim()).filter(x => chars(x).length >= MIN_SAME && !labels.includes(x))
  const label = labels.length > 0 ? new RegExp(labels.map(l => escaped(l)).join('|'), 'g') : null
  const patterns: [CheckKind, RegExp | null][] = [
    ['label', label], ['same', wholeValues([...new Set(replaced)])], ['email', EMAIL], ['date', DATE], ['number', NUMBER],
  ]
  const repeats = repeatsOf(letter, placements)
  const out: FixedValue[] = []
  for (const p of letter.paragraphs) {
    const inPart = repeats.filter(r => r.part === p.part)
    if (inPart.some(r => inSamples(p, r))) {
      continue
    }
    const repeated = inPart.some(r => p.rows.includes(r.row))
    for (const stretch of fixedStretches(p, placements)) {
      const found = valuesOf(stretch, textIn(letter, stretch), patterns, repeated)
      out.push(...(p.lock ? found.map(v => ({ ...v, kind: 'floating' as const })) : found))
    }
  }
  return out
}

function valuesOf (stretch: Range, text: string, patterns: readonly [CheckKind, RegExp | null][], repeated: boolean): FixedValue[] {
  if (!HAS_WORD.test(text)) {
    return []
  }
  const found: FixedValue[] = []
  for (const [kind, pattern] of patterns) {
    if (!pattern || (repeated && kind !== 'label')) {
      continue
    }
    const fresh = matches(stretch, text, pattern, kind)
      .filter(v => kind !== 'number' || v.text.replaceAll(/\D/g, '').length >= MIN_DIGITS)
      .filter(v => found.every(f => v.to <= f.from || f.to <= v.from))
    found.push(...fresh)
  }
  // On a repeated row the whole text is copied to every line, whatever it says.
  if (repeated && found.length === 0) {
    return [trimmed(stretch, text)]
  }
  return found.toSorted((a, b) => a.from - b.from)
}
