import type { LetterField } from '@/api/types'
/**
 * State of the screen placing the fields of a letter (GLD-120). The mouse and
 * the keyboard end in the same functions; the rules are in utils/letterOutline.ts.
 */
import type { useI18n } from 'vue-i18n'
import { computed, inject, type InjectionKey, reactive, shallowRef } from 'vue'
import { fixedValues } from '@/utils/letterChecks'
import {
  firstPosition, type Keys, type Letter, listOf, type Message, moveCursor, paragraphAt, type Placement, type Range, refusal, repeatsOf, textIn,
} from '@/utils/letterOutline'
import { fieldLabel } from '@/utils/letters'

/** What the next click, drop or Enter places: a field of the catalogue, or a field of the letter to move. */
export type Held = { field: string } | { placement: number }

/** Identifies our own drags: a dropped file or text is ignored. */
export const DRAG_TYPE = 'application/x-goeland-letter-field'

/** The id of the letter area, which takes the focus back after a choice. */
export const LETTER_ID = 'letter-text'

const MAX_UNDO = 50
/** Characters shown on each side of an insertion point. */
const CONTEXT = 25

export function createLetterEditor (t: ReturnType<typeof useI18n>['t'], letter: Letter, fields: LetterField[], initial: Placement[]) {
  const state = reactive({
    placements: initial,
    cursor: null as Range | null,
    held: null as Held | null,
    message: '',
    problem: false,
    dirty: false,
  })
  /** The states before each change, and whether they were already unsaved. */
  const past = shallowRef<{ placements: Placement[], dirty: boolean }[]>([])
  const repeats = computed(() => repeatsOf(letter, state.placements))
  const checks = computed(() => fixedValues(letter, state.placements, fields))
  const cut = computed(() => [...new Set(state.placements.filter(p => paragraphAt(letter, p)?.fixedHeight).map(p => labelOf(p.fieldCode)))])

  const labelOf = (code: string) => fieldLabel(code, fields)
  const count = (code: string) => state.placements.filter(p => p.fieldCode === code).length
  const repeatAt = (part: string, row: number) => repeats.value.find(r => r.part === part && r.row === row)
  const isSample = (part: string, row: number) => repeats.value.some(r => r.part === part && r.samples.includes(row))

  function say (message: Message | null, problem = false) {
    state.message = message ? t(message.key, message.params ?? {}) : ''
    state.problem = problem
  }

  function change (placements: Placement[]) {
    past.value = [...past.value.slice(1 - MAX_UNDO), { placements: state.placements, dirty: state.dirty }]
    state.placements = placements
    state.held = null
    state.dirty = true
  }

  function undo () {
    const last = past.value.at(-1)
    if (!last) {
      return
    }
    past.value = past.value.slice(0, -1)
    state.placements = last.placements
    state.dirty = last.dirty
    state.held = null
    say({ key: 'letterEditor.said.undone' })
  }

  /** Puts what is held on a range. */
  function place (range: Range, held: Held | null = state.held): boolean {
    if (!held) {
      return false
    }
    const moving = 'placement' in held ? held.placement : -1
    const code = 'field' in held ? held.field : state.placements[held.placement]?.fieldCode
    if (!code) {
      return false
    }
    const placement: Placement = { part: range.part, paragraph: range.paragraph, from: range.from, to: range.to, fieldCode: code }
    const others = state.placements.filter((_, i) => i !== moving)
    const why = refusal(letter, fields, placement, others)
    if (why) {
      say(why, true)
      return false
    }
    const newRow = !!listOf(code) && !repeatsOf(letter, others).some(r => r.list === listOf(code))
    change(moving < 0 ? [...others, placement] : state.placements.map((p, i) => (i === moving ? placement : p)))
    state.cursor = null
    sayPlaced(placement, moving >= 0, newRow)
    return true
  }

  function sayPlaced (placement: Placement, moved: boolean, newRow: boolean) {
    const paragraph = paragraphAt(letter, placement)
    const text = textIn(letter, placement)
    let key = paragraph?.text.length ? 'inserted' : 'filled'
    if (text) {
      key = 'replaced'
    }
    if (moved) {
      key = 'moved'
    }
    const notes = [t(`letterEditor.said.${key}`, { field: labelOf(placement.fieldCode), text })]
    if (newRow) {
      const repeat = repeatsOf(letter, state.placements).find(r => r.list === listOf(placement.fieldCode))
      notes.push(t('letterEditor.said.repeated', { list: labelOf(listOf(placement.fieldCode)), n: repeat?.samples.length ?? 0 }))
    }
    if (paragraph?.fixedHeight) {
      notes.push(t('letterEditor.fixedHeight'))
    }
    state.message = notes.join(' ')
    state.problem = !!paragraph?.fixedHeight
  }

  function remove (index: number) {
    const p = state.placements[index]
    if (!p) {
      return
    }
    change(state.placements.filter((_, i) => i !== index))
    say({ key: `letterEditor.said.${p.from === p.to ? 'removedInserted' : 'removed'}`, params: { field: labelOf(p.fieldCode) } })
  }

  /** Takes a field; a place chosen first is enough, without a second gesture. */
  function hold (held: Held) {
    if ('field' in held && state.cursor) {
      place(state.cursor, held)
      return
    }
    state.held = held
    const code = 'field' in held ? held.field : state.placements[held.placement]?.fieldCode ?? ''
    say({ key: 'letterEditor.said.held', params: { field: labelOf(code) } })
  }

  function release () {
    state.held = null
    state.cursor = null
    say(null)
  }

  function setCursor (range: Range) {
    state.cursor = range
    const text = textIn(letter, range)
    if (text) {
      say({ key: 'letterEditor.said.selected', params: { text } })
      return
    }
    const around = paragraphAt(letter, range)?.text ?? []
    const before = around.slice(Math.max(0, range.from - CONTEXT), range.from).join('')
    const after = around.slice(range.from, range.from + CONTEXT).join('')
    say({ key: around.length > 0 ? 'letterEditor.said.between' : 'letterEditor.said.blank', params: { before, after } })
  }

  function move (keys: Keys) {
    const start = state.cursor ?? firstPosition(letter)
    if (start) {
      setCursor(moveCursor(letter, state.placements, start, keys))
    }
  }

  /** Enter in the letter: places what is held, or tells to choose a field. */
  function confirm (): boolean {
    if (!state.cursor) {
      const first = firstPosition(letter)
      if (first) {
        setCursor(first)
      }
      return false
    }
    if (!state.held) {
      return true
    }
    place(state.cursor)
    return false
  }

  return { state, letter, fields, past, repeats, checks, cut, labelOf, count, repeatAt, isSample, say, undo, place, remove, hold, release, setCursor, move, confirm }
}

export type LetterEditor = ReturnType<typeof createLetterEditor>

export const letterEditorKey: InjectionKey<LetterEditor> = Symbol('letter editor')

/** The editor of the letter shown around a component. */
export function useLetterEditor (): LetterEditor {
  const editor = inject(letterEditorKey)
  if (!editor) {
    throw new Error('no letter editor is provided')
  }
  return editor
}
