import type { LetterOutline } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { type Placement, readOutline } from '@/utils/letterOutline'
import { createLetterEditor } from '../useLetterEditor'

const BODY = 'word/document.xml'
const outline: LetterOutline = {
  parts: [{ name: BODY, kind: 'LETTER_PART_KIND_BODY', blocks: [{ paragraph: { index: 0, texts: [{ text: 'Affaire 900001 du jour', to: 22 }] } }] }],
}
const fields = [{ code: 'case.reference', label: 'Affaire : référence' }, { code: 'letter.date', label: 'Date de la lettre' }]
const range = (from: number, to: number) => ({ part: BODY, paragraph: 0, from, to })
const editorOf = (initial: Placement[] = []) => createLetterEditor(((key: string) => key) as never, readOutline(outline), fields, initial)

describe('letter editor', () => {
  it('knows after an undo whether something is left to save', () => {
    const editor = editorOf()
    editor.place(range(8, 14), { field: 'case.reference' })
    editor.place(range(18, 22), { field: 'letter.date' })
    editor.undo()
    expect(editor.state.dirty).toBe(true)
    editor.undo()
    expect([editor.state.dirty, editor.state.placements.length]).toEqual([false, 0])
  })

  it('keeps an uploaded letter unsaved, whatever is undone', () => {
    const editor = editorOf()
    editor.state.dirty = true
    editor.place(range(8, 14), { field: 'case.reference' })
    editor.undo()
    expect(editor.state.dirty).toBe(true)
  })

  it('says that a text comes back only when the removed field replaced one', () => {
    const editor = editorOf([{ ...range(8, 14), fieldCode: 'case.reference' }, { ...range(22, 22), fieldCode: 'letter.date' }])
    editor.remove(1)
    expect(editor.state.message).toBe('letterEditor.said.removedInserted')
    editor.remove(0)
    expect(editor.state.message).toBe('letterEditor.said.removed')
  })
})
