import type { LetterBlock, LetterField, LetterOutline } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { fixedValues } from '../letterChecks'
import { drawnPieces, firstPosition, moveCursor, type Placement, readOutline, readPlacements, refusal, repeatsOf } from '../letterOutline'

const BODY = 'word/document.xml'
function paragraph (index: number, text: string, extra = {}): LetterBlock {
  return {
    paragraph: { index, texts: text ? [{ text, to: [...text].length }] : [], ...extra },
  }
}
const row = (index: number, paragraphs: LetterBlock[], sampleRows?: number[]) => ({ index, sampleRows, cells: paragraphs.map(p => ({ columns: 1, blocks: [p] })) })

const outline: LetterOutline = {
  parts: [
    { name: 'word/header1.xml', kind: 'LETTER_PART_KIND_HEADER', blocks: [paragraph(0, 'Parcs', { isFixedHeight: true })] },
    { name: BODY, kind: 'LETTER_PART_KIND_BODY', blocks: [
      paragraph(0, '𝒜ffaire 900001 du 11.03.2030'),
      { table: { rows: [
        row(0, [paragraph(1, 'Essence'), paragraph(2, 'Préavis')]),
        row(1, [paragraph(3, 'Tilleul'), paragraph(4, 'positif')], [2]),
        row(2, [paragraph(5, 'Bouleau'), paragraph(6, 'négatif')]),
      ] } },
      paragraph(7, 'Rappel : affaire 900001, [Date de la lettre], parcs@example.org'),
      paragraph(8, 'Page 1', { texts: [{ text: 'Page ', to: 5 }, { text: '1', from: 5, to: 6, lock: 'LETTER_LOCK_COMPUTED' }] }),
    ] },
  ],
}
const fields: LetterField[] = [
  { code: 'letter.date', label: 'Date de la lettre' },
  { code: 'case.reference', label: 'Affaire : référence' },
  { code: 'trees[]', label: 'Arbres', isList: true },
  { code: 'trees[].name', label: 'Arbres : nom' },
]
const letter = readOutline(outline)
const at = (fieldCode: string, index: number, from: number, to: number, part = BODY): Placement => ({ fieldCode, part, paragraph: index, from, to })
const reference = at('case.reference', 0, 8, 14)
const tree = at('trees[].name', 3, 0, 7)
const why = (p: Placement, others: Placement[] = []) => refusal(letter, fields, p, others)?.key.replace('letterEditor.', '')

describe('letter outline', () => {
  it('reads the paragraphs in order, with their row', () => {
    expect(letter.paragraphs.map(p => [p.part === BODY, p.index, p.row])).toEqual([
      [false, 0, -1], [true, 0, -1], [true, 1, 0], [true, 2, 0], [true, 3, 1], [true, 4, 1], [true, 5, 2], [true, 6, 2], [true, 7, -1], [true, 8, -1],
    ])
    expect(readPlacements([{ fieldCode: 'x', part: BODY }])).toEqual([at('x', 0, 0, 0)])
    expect(firstPosition(letter)).toEqual({ part: BODY, paragraph: 0, from: 0, to: 0 })
  })

  it('repeats the row of a column and removes its examples', () => {
    expect(repeatsOf(letter, [reference, tree])).toEqual([{ list: 'trees[]', part: BODY, row: 1, samples: [2] }])
  })

  it('says why a field cannot go somewhere', () => {
    expect(why(reference)).toBeUndefined()
    expect(why(at('letter.date', 0, 10, 12), [reference])).toBe('refused.taken')
    expect(why(at('letter.date', 0, 10, 10), [reference])).toBe('refused.taken')
    expect(why(at('letter.date', 0, 14, 14), [reference])).toBeUndefined()
    expect(why(at('letter.date', 8, 0, 6))).toBe('lock.LETTER_LOCK_COMPUTED')
    expect(why(at('trees[].name', 0, 0, 2))).toBe('refused.needsRow')
    expect(why(at('trees[].name', 5, 0, 7), [tree])).toBe('refused.sample')
    expect(why(at('trees[].name', 1, 0, 7), [tree])).toBe('refused.oneRow')
    expect(why(at('trees[].name', 4, 0, 7), [tree])).toBeUndefined()
    expect(why(at('parcels[].name', 4, 0, 7), [tree])).toBe('refused.otherList')
    expect(why(at('letter.date', 4, 0, 7), [tree])).toBe('refused.notAColumn')
    expect(why(tree, [at('letter.date', 6, 0, 7)])).toBe('refused.rowHasFields')
  })

  it('keeps the fields out of a table nested in a repeated or an example row', () => {
    const cell = (...blocks: LetterBlock[]) => ({ columns: 1, blocks })
    const nested = (index: number, p: number) => ({ table: { rows: [row(index, [paragraph(p, 'texte')])] } })
    const deep = readOutline({ parts: [{ name: BODY, kind: 'LETTER_PART_KIND_BODY', blocks: [{ table: { rows: [
      { index: 0, sampleRows: [2], cells: [cell(paragraph(0, 'Tilleul'), nested(1, 1))] },
      { index: 2, cells: [cell(paragraph(2, 'Bouleau'), nested(3, 3))] },
    ] } }] }] })
    const model = at('trees[].name', 0, 0, 7)
    const key = (p: Placement, others: Placement[]) => refusal(deep, fields, p, others)?.key
    expect(key(at('letter.date', 1, 0, 5), [model])).toBe('letterEditor.refused.nested')
    expect(key(at('trees[].name', 1, 0, 5), [model])).toBe('letterEditor.refused.nested')
    expect(key(at('letter.date', 3, 0, 5), [model])).toBe('letterEditor.refused.sample')
    expect(key(model, [at('letter.date', 3, 0, 5)])).toBe('letterEditor.refused.rowHasFields')
    expect(key(at('letter.date', 1, 0, 5), [])).toBeUndefined()
  })

  it('replaces a link whole, never one of its ends', () => {
    const link = readOutline({ parts: [{ name: BODY, kind: 'LETTER_PART_KIND_BODY', blocks: [paragraph(0, '', { texts: [
      { text: 'voir ', to: 5 }, { text: 'le site', from: 5, to: 12, group: 1 }, { text: ' ou', from: 12, to: 15 },
    ] })] }] })
    const select = (from: number, to: number) => refusal(link, fields, at('letter.date', 0, from, to), [])?.key
    expect(select(2, 14)).toBeUndefined()
    expect(select(6, 9)).toBeUndefined()
    expect(select(2, 8)).toBe('letterEditor.refused.edge')
    expect(select(8, 14)).toBe('letterEditor.refused.edge')
  })

  it('draws the fields, the selection and the caret, counting code points', () => {
    const body = letter.paragraphs[1]!
    const pieces = drawnPieces(body, { placements: [{ ...reference, index: 4 }], flags: [], cursor: { ...reference, from: 0, to: 7 } })
    expect(pieces.map(p => [p.kind, p.text, !!p.selected])).toEqual([
      ['text', '𝒜ffaire', true], ['text', ' ', false], ['field', '900001', false], ['text', ' du 11.03.2030', false],
    ])
    const inserted = drawnPieces(letter.paragraphs[0]!, { placements: [{ ...reference, from: 5, to: 5, index: 0 }], flags: [], cursor: { ...reference, from: 0, to: 0 } })
    expect(inserted.map(p => p.kind)).toEqual(['caret', 'text', 'field'])
  })

  it('moves the cursor with the keyboard, crossing a field at once', () => {
    const start = { part: BODY, paragraph: 0, from: 8, to: 8 }
    const go = (key: string, extend = false, word = false) => {
      const { paragraph, from, to } = moveCursor(letter, [reference], start, { key, extend, word })
      return [paragraph, from, to]
    }
    expect(go('ArrowRight')).toEqual([0, 14, 14])
    expect(go('ArrowLeft', false, true)).toEqual([0, 7, 7])
    expect(go('ArrowLeft', true)).toEqual([0, 7, 8])
    // A word stops at a field touching it.
    const glued = { ...reference, from: 3, to: 5 }
    expect(moveCursor(letter, [glued], { ...start, from: 0, to: 0 }, { key: 'ArrowRight', extend: false, word: true }).from).toBe(3)
    expect(go('End', true)).toEqual([0, 8, 28])
    expect(go('Home')).toEqual([0, 0, 0])
    expect(go('ArrowDown')).toEqual([1, 0, 0])
  })

  it('reports the values left as fixed text', () => {
    const found = fixedValues(letter, [reference, tree], fields).map(v => [v.kind, v.text, v.paragraph])
    expect(found).toEqual([
      ['date', '11.03.2030', 0],
      ['row', 'positif', 4],
      ['same', '900001', 7],
      ['label', '[Date de la lettre]', 7],
      ['email', 'parcs@example.org', 7],
    ])
    const [date] = fixedValues(letter, [reference], fields)
    expect(letter.paragraphs[1]!.text.slice(date!.from, date!.to).join('')).toBe('11.03.2030')
  })

  it('reports the values of a floating text box apart, and the dates of the three languages', () => {
    const text = 'Le 1er mars 2030, am 3. März 2031, on 4 May 2032 or June 5, 2033; 12 arbres'
    const read = (extra = {}) => fixedValues(readOutline({ parts: [{ name: BODY, kind: 'LETTER_PART_KIND_BODY', blocks: [paragraph(0, text, extra)] }] }), [], fields)
    expect(read().map(v => [v.kind, v.text])).toEqual([
      ['date', '1er mars 2030'], ['date', '3. März 2031'], ['date', '4 May 2032'], ['date', 'June 5, 2033'],
    ])
    expect(read({ lock: 'LETTER_LOCK_FLOATING' }).map(v => v.kind)).toEqual(['floating', 'floating', 'floating', 'floating'])
  })
})
