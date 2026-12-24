/**
 * Pure functions on the outline of a letter being prepared (GLD-120): its
 * paragraphs in reading order, the rules of a placement, the pieces to draw and
 * the keyboard cursor. The server checks every placement again
 * (internal/lettertemplate/document.go).
 */
import type { LetterBlock, LetterField, LetterLock, LetterOutline, LetterPartKind, LetterPlacement } from '@/api/types'
import { fieldLabel } from './letters'

/** A selection, or an insertion point when from equals to. Positions count code points, as the server does. */
export interface Range {
  part: string
  paragraph: number
  from: number
  to: number
}

export interface Placement extends Range {
  fieldCode: string
}

export interface TextPiece {
  text: string
  from: number
  to: number
  bold: boolean
  italic: boolean
  group: number
  lock?: LetterLock
}

export interface Paragraph {
  part: string
  kind: LetterPartKind
  index: number
  /** The table row holding it, or -1. */
  row: number
  /** That row, then the rows its table is nested in. */
  rows: number[]
  pieces: TextPiece[]
  /** Its characters, one code point each. */
  text: string[]
  lock?: LetterLock
  fixedHeight: boolean
  hasImage: boolean
}

export interface Row {
  index: number
  samples: number[]
  cells: { columns: number, blocks: Block[] }[]
}

/** A paragraph, or a table given by its rows. */
export interface Block {
  paragraph?: Paragraph
  rows?: Row[]
}

export interface Part {
  name: string
  kind: LetterPartKind
  blocks: Block[]
}

export interface Letter {
  parts: Part[]
  /** Every paragraph, in reading order. */
  paragraphs: Paragraph[]
  rows: { part: string, row: Row }[]
}

/** The row repeated for the elements of a list, with the example rows removed below it. */
export interface Repeat {
  list: string
  part: string
  row: number
  samples: number[]
}

/** A translated message, by key. */
export interface Message {
  key: string
  params?: Record<string, string | number>
}

const NO_LOCK: LetterLock = 'LETTER_LOCK_UNSPECIFIED'

/** The characters of a text as the server counts them; a JavaScript index would differ. */
export const chars = (s: string): string[] => [...s]

const lockOf = (lock?: LetterLock) => (lock === NO_LOCK ? undefined : lock)

/** Reads the answer of the server, whose JSON leaves out zeros and empty lists. */
export function readOutline (outline: LetterOutline): Letter {
  const letter: Letter = { parts: [], paragraphs: [], rows: [] }
  for (const source of outline.parts ?? []) {
    const part = { name: source.name ?? '', kind: source.kind ?? 'LETTER_PART_KIND_UNSPECIFIED' }
    letter.parts.push({ ...part, blocks: (source.blocks ?? []).map(b => readBlock(letter, part, b, [])) })
  }
  return letter
}

function readBlock (letter: Letter, part: Pick<Part, 'name' | 'kind'>, block: LetterBlock, rows: number[]): Block {
  if (!block.paragraph) {
    return { rows: (block.table?.rows ?? []).map(r => {
      const read: Row = { index: r.index ?? 0, samples: r.sampleRows ?? [], cells: [] }
      letter.rows.push({ part: part.name, row: read })
      read.cells = (r.cells ?? []).map(c => ({
        columns: c.columns || 1,
        blocks: (c.blocks ?? []).map(b => readBlock(letter, part, b, [read.index, ...rows])),
      }))
      return read
    }) }
  }
  const source = block.paragraph
  const pieces = (source.texts ?? []).map(x => ({
    text: x.text ?? '', from: x.from ?? 0, to: x.to ?? 0, bold: !!x.bold, italic: !!x.italic, group: x.group ?? 0, lock: lockOf(x.lock),
  }))
  const paragraph: Paragraph = {
    part: part.name,
    kind: part.kind,
    index: source.index ?? 0,
    row: rows[0] ?? -1,
    rows,
    pieces,
    text: chars(pieces.map(x => x.text).join('')),
    lock: lockOf(source.lock),
    fixedHeight: !!source.isFixedHeight,
    hasImage: !!source.hasImage,
  }
  letter.paragraphs.push(paragraph)
  return { paragraph }
}

/** The placements of the server, zeros included. */
export function readPlacements (placements: readonly LetterPlacement[] = []): Placement[] {
  return placements.map(p => ({ fieldCode: p.fieldCode ?? '', part: p.part ?? '', paragraph: p.paragraph ?? 0, from: p.from ?? 0, to: p.to ?? 0 }))
}

export function inParagraph (a: Pick<Range, 'part' | 'paragraph'>, b: Pick<Range, 'part' | 'paragraph'>): boolean {
  return a.part === b.part && a.paragraph === b.paragraph
}

export function paragraphAt (letter: Letter, at: Pick<Range, 'part' | 'paragraph'>): Paragraph | undefined {
  return letter.paragraphs.find(p => p.part === at.part && p.index === at.paragraph)
}

export function textIn (letter: Letter, range: Range): string {
  return paragraphAt(letter, range)?.text.slice(range.from, range.to).join('') ?? ''
}

/** The list a column belongs to: "trees[]" for "trees[].name", or an empty text. */
export function listOf (code: string): string {
  const at = code.indexOf('[]')
  return at > 0 && code.length > at + 2 ? code.slice(0, at + 2) : ''
}

/** The rows repeated, which follow from the columns placed. */
export function repeatsOf (letter: Letter, placements: readonly Placement[]): Repeat[] {
  const repeats: Repeat[] = []
  for (const p of placements) {
    const list = listOf(p.fieldCode)
    const row = paragraphAt(letter, p)?.row ?? -1
    if (list && row >= 0 && repeats.every(r => r.list !== list)) {
      repeats.push({ list, part: p.part, row, samples: samplesOf(letter, p.part, row) })
    }
  }
  return repeats
}

function samplesOf (letter: Letter, part: string, row: number): number[] {
  return letter.rows.find(r => r.part === part && r.row.index === row)?.row.samples ?? []
}

/** On an example row removed from the letters, or in a table inside one. */
export const inSamples = (paragraph: Paragraph, repeat: Repeat) => paragraph.rows.some(r => repeat.samples.includes(r))

const overlaps = (a: Range, b: Range) => inParagraph(a, b) && a.from < b.to && b.from < a.to

/** Why nothing can go at a place of a paragraph. */
function spotRefusal (paragraph: Paragraph, range: Range, others: readonly Placement[]): Message | null {
  if (paragraph.lock) {
    return { key: `letterEditor.lock.${paragraph.lock}` }
  }
  if (range.from === range.to) {
    if (others.some(o => inParagraph(o, range) && o.from < range.from && range.from < o.to)) {
      return { key: 'letterEditor.refused.taken' }
    }
    // The new text takes the style of the piece before it, which a computed value cannot give.
    const piece = paragraph.pieces.find(x => range.from <= x.to)
    return piece?.lock === 'LETTER_LOCK_COMPUTED' ? { key: `letterEditor.lock.${piece.lock}` } : null
  }
  if (others.some(o => overlaps(range, o))) {
    return { key: 'letterEditor.refused.taken' }
  }
  const pieces = paragraph.pieces.filter(x => x.from < range.to && x.to > range.from)
  const locked = pieces.find(x => x.lock)
  if (locked) {
    return { key: `letterEditor.lock.${locked.lock}` }
  }
  // A link inside the selection is replaced whole: only the two ends count, as on the server.
  return pieces[0]?.group === pieces.at(-1)?.group ? null : { key: 'letterEditor.refused.edge' }
}

/** Why a column cannot go on a row, others being the fields already placed. */
function columnRefusal (letter: Letter, paragraph: Paragraph, list: string, others: readonly Placement[]): string {
  if (paragraph.row < 0) {
    return 'needsRow'
  }
  const repeats = repeatsOf(letter, others)
  const here = repeats.find(r => r.part === paragraph.part && r.row === paragraph.row)
  if (here) {
    return here.list === list ? '' : 'otherList'
  }
  if (repeats.some(r => r.list === list)) {
    return 'oneRow'
  }
  const wanted = new Set([paragraph.row, ...samplesOf(letter, paragraph.part, paragraph.row)])
  const busy = others.some(o => o.part === paragraph.part && paragraphAt(letter, o)?.rows.some(r => wanted.has(r)))
  return busy ? 'rowHasFields' : ''
}

/** Why a field cannot go somewhere, or null; others are the other fields of the letter. */
export function refusal (letter: Letter, fields: readonly LetterField[], placement: Placement, others: readonly Placement[]): Message | null {
  const paragraph = paragraphAt(letter, placement)
  if (!paragraph) {
    return { key: 'letterEditor.refused.edge' }
  }
  const spot = spotRefusal(paragraph, placement, others)
  if (spot) {
    return spot
  }
  const repeats = repeatsOf(letter, others).filter(r => r.part === paragraph.part)
  if (repeats.some(r => inSamples(paragraph, r))) {
    return { key: 'letterEditor.refused.sample' }
  }
  if (repeats.some(r => r.row !== paragraph.row && paragraph.rows.includes(r.row))) {
    return { key: 'letterEditor.refused.nested' }
  }
  const list = listOf(placement.fieldCode)
  if (list) {
    const why = columnRefusal(letter, paragraph, list, others)
    return why ? { key: `letterEditor.refused.${why}`, params: { list: fieldLabel(list, fields) } } : null
  }
  const here = repeats.find(r => r.row === paragraph.row)
  return here ? { key: 'letterEditor.refused.notAColumn', params: { list: fieldLabel(here.list, fields) } } : null
}

/** A piece of a paragraph as it is drawn. */
export interface DrawnPiece {
  kind: 'text' | 'field' | 'caret'
  from: number
  text: string
  bold?: boolean
  italic?: boolean
  lock?: LetterLock
  selected?: boolean
  /** To read again before saving (utils/letterChecks.ts). */
  flagged?: boolean
  /** The position of the field in the list of placements. */
  placement?: number
}

interface Marks {
  placements: readonly (Range & { index: number })[]
  flags: readonly Range[]
  cursor: Range | null
}

/** Cuts a paragraph where the style, a field, a mark, the selection or the caret changes. */
export function drawnPieces (paragraph: Paragraph, marks: Marks): DrawnPiece[] {
  const { placements, flags, cursor } = marks
  const ranges = [...paragraph.pieces, ...placements, ...flags, ...(cursor ? [cursor] : [])]
  const cuts = [...new Set([0, paragraph.text.length, ...ranges.flatMap(r => [r.from, r.to])])].toSorted((a, b) => a - b)
  const caret = cursor && cursor.from === cursor.to ? cursor.from : -1
  return cuts.flatMap((at, i) => {
    const out: DrawnPiece[] = placements
      .filter(p => p.from === at && p.to === at)
      .map(p => ({ kind: 'field', from: at, text: '', placement: p.index }))
    if (at === caret) {
      out.push({ kind: 'caret', from: at, text: '' })
    }
    const next = cuts[i + 1]
    const piece = next === undefined ? null : pieceBetween(paragraph, marks, at, next)
    return piece ? [...out, piece] : out
  })
}

/** The field starting at a cut or the text up to the next one; null inside a field. */
function pieceBetween (paragraph: Paragraph, { placements, flags, cursor }: Marks, at: number, next: number): DrawnPiece | null {
  const field = placements.find(p => p.from <= at && at < p.to)
  if (field) {
    return field.from === at ? { kind: 'field', from: at, text: paragraph.text.slice(at, field.to).join(''), placement: field.index } : null
  }
  const source = paragraph.pieces.find(x => x.from <= at && at < x.to)
  if (!source) {
    return null
  }
  const covers = (r: Range | null) => !!r && r.from <= at && next <= r.to
  return {
    kind: 'text', from: at, text: paragraph.text.slice(at, next).join(''), bold: source.bold, italic: source.italic, lock: source.lock,
    selected: covers(cursor), flagged: flags.some(f => covers(f)),
  }
}

/** The start of the letter itself, its headers coming before it. */
export function firstPosition (letter: Letter): Range | null {
  const first = letter.paragraphs.find(p => p.kind === 'LETTER_PART_KIND_BODY') ?? letter.paragraphs[0]
  return first ? { part: first.part, paragraph: first.index, from: 0, to: 0 } : null
}

export interface Keys {
  key: string
  /** Shift: extends the selection; the up and down arrows ignore it. */
  extend: boolean
  /** Ctrl: moves by word. */
  word: boolean
}

/** The keyboard cursor after an arrow, Home or End. */
export function moveCursor (letter: Letter, placements: readonly Placement[], cursor: Range, keys: Keys): Range {
  const paragraph = paragraphAt(letter, cursor)
  if (!paragraph) {
    return cursor
  }
  if (keys.key === 'ArrowUp' || keys.key === 'ArrowDown') {
    const next = letter.paragraphs[letter.paragraphs.indexOf(paragraph) + (keys.key === 'ArrowUp' ? -1 : 1)]
    return next ? { part: next.part, paragraph: next.index, from: 0, to: 0 } : cursor
  }
  const here = placements.filter(p => inParagraph(p, cursor))
  const step = (at: number, by: 1 | -1) => stepFrom(paragraph.text, here, at, by, keys.word)
  return { ...cursor, ...(keys.extend ? extended(cursor, keys.key, paragraph.text.length, step) : moved(cursor, keys.key, paragraph.text.length, step)) }
}

type Step = (at: number, by: 1 | -1) => number

function extended ({ from, to }: Range, key: string, end: number, step: Step): Pick<Range, 'from' | 'to'> {
  if (key === 'Home') {
    return { from: 0, to }
  }
  if (key === 'End') {
    return { from, to: end }
  }
  if (key === 'ArrowRight') {
    return { from, to: step(to, 1) }
  }
  return to > from ? { from, to: Math.max(step(to, -1), from) } : { from: step(from, -1), to }
}

function moved ({ from, to }: Range, key: string, end: number, step: Step): Pick<Range, 'from' | 'to'> {
  let at = 0
  switch (key) {
    case 'End': {
      at = end
      break
    }
    case 'ArrowRight': {
      at = from === to ? step(to, 1) : to
      break
    }
    case 'ArrowLeft': { {
      at = from === to ? step(from, -1) : from
      // No default
    }
    break
    }
  }
  return { from: at, to: at }
}

/** One character further, or one word; a field is crossed in one step. */
function stepFrom (text: readonly string[], fields: readonly Placement[], at: number, by: 1 | -1, word: boolean): number {
  const field = fields.find(p => p.to > p.from && (by > 0 ? p.from : p.to) === at)
  if (field) {
    return by > 0 ? field.to : field.from
  }
  const isWord = (i: number) => /[\p{L}\p{N}]/u.test(text[i] ?? '')
  const atField = (i: number) => fields.some(p => p.to > p.from && (p.from === i || p.to === i))
  let next = Math.min(Math.max(at + by, 0), text.length)
  while (word && !atField(next) && next > 0 && next < text.length && isWord(next - 1) && isWord(next)) {
    next += by
  }
  return next
}

/** The position of a point of the page inside the drawn letter (data-* of LetterParagraphView.vue). */
export function positionOf (node: Node | null, offset: number): (Pick<Range, 'part' | 'paragraph'> & { at: number }) | null {
  const element = node instanceof Element ? node : node?.parentElement
  const paragraph = element?.closest<HTMLElement>('[data-paragraph]')
  if (!node || !element || !paragraph) {
    return null
  }
  const where = { part: paragraph.dataset.part ?? '', paragraph: Number(paragraph.dataset.paragraph) }
  const piece = element.closest<HTMLElement>('[data-from]')
  if (piece) {
    const inText = node.nodeType === Node.TEXT_NODE && piece.dataset.placement === undefined
    const before = inText ? chars((node.textContent ?? '').slice(0, offset)).length : 0
    return { ...where, at: Number(piece.dataset.from) + before }
  }
  // A point between pieces: the start of the next one, or the end.
  const next = node === paragraph
    ? Array.from(paragraph.childNodes).slice(offset).find((n): n is HTMLElement => n instanceof HTMLElement && !!n.dataset.from)
    : undefined
  if (next) {
    return { ...where, at: Number(next.dataset.from) }
  }
  return { ...where, at: node === paragraph && offset === 0 ? 0 : Number(paragraph.dataset.length) }
}
