<script setup lang="ts">
  import { onBeforeUnmount, onMounted, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import LetterBlocks from '@/components/letter/LetterBlocks.vue'
  import { DRAG_TYPE, type Held, LETTER_ID, useLetterEditor } from '@/composables/useLetterEditor'
  import { type Block, paragraphAt, positionOf, type Range } from '@/utils/letterOutline'

  // The letter being prepared (GLD-120): a selection, a click, a drop or the
  // keyboard chooses where a field goes. It shows the text and its positions,
  // not the layout of Word, which the preview shows.
  const emit = defineEmits<{ choose: [] }>()
  const { t } = useI18n()
  const editor = useLetterEditor()
  const { state } = editor

  type Point = NonNullable<ReturnType<typeof positionOf>>
  const point = (p: Point): Range => ({ part: p.part, paragraph: p.paragraph, from: p.at, to: p.at })

  function hasFixedHeight (blocks: Block[]): boolean {
    return blocks.some(b => (b.paragraph?.fixedHeight && b.paragraph.text.length > 0) || b.rows?.some(r => r.cells.some(c => hasFixedHeight(c.blocks))))
  }

  /** The pause most systems allow between the clicks of a double click. */
  const MULTI_CLICK_MS = 500
  let pending = 0

  /** Reads the selection of the browser, which our own highlight then replaces. */
  function readSelection (e: MouseEvent) {
    window.clearTimeout(pending)
    if (e.target instanceof Element && e.target.closest('.pill')) return
    const selection = window.getSelection()
    const range = selection?.rangeCount ? selectedRange(selection, e.detail) : null
    selection?.removeAllRanges()
    if (!range) return
    if (!state.held) {
      editor.setCursor(range)
      return
    }
    // A click may start a double click, which selects the word to replace, and
    // that one a triple click, which selects the paragraph.
    if (range.from === range.to || e.detail === 2) {
      const held = state.held
      pending = window.setTimeout(() => placeLater(range, held), MULTI_CLICK_MS)
    } else {
      editor.place(range)
    }
  }

  /** Places what was held at the click, unless it was released since; a field taken since stays held. */
  function placeLater (range: Range, held: Held) {
    const now = state.held
    if (!now) return
    editor.place(range, held)
    if (now !== held) editor.hold(now)
  }

  function selectedRange (selection: Selection, clicks: number): Range | null {
    const dom = selection.getRangeAt(0)
    const start = positionOf(dom.startContainer, dom.startOffset)
    if (!start) return null
    if (selection.isCollapsed) return point(start)
    const end = positionOf(dom.endContainer, dom.endOffset)
    if (end?.part === start.part && end.paragraph === start.paragraph) return { ...point(start), to: Math.max(end.at, start.at) }
    // A triple click ends at the start of the next paragraph.
    if (clicks >= 3 || !end || end.at === 0) return { ...point(start), to: paragraphAt(editor.letter, start)?.text.length ?? start.at }
    editor.say({ key: 'letterEditor.refused.oneParagraph' }, true)
    return null
  }

  // The drop marker is drawn above the letter: changing the text under the
  // pointer would make the browser lose the drop.
  const marker = ref<{ left: string, top: string, height: string } | null>(null)
  function unmark () {
    marker.value = null
  }

  function mark (paragraph: HTMLElement, caret: Caret | null) {
    const box = paragraph.getBoundingClientRect()
    let at = { x: caret ? box.left : box.right, y: box.top, height: Math.min(box.height, 22) }
    if (caret?.node.nodeType === Node.TEXT_NODE) {
      const range = document.createRange()
      range.setStart(caret.node, caret.offset)
      const c = range.getClientRects()[0]
      if (c) at = { x: c.left, y: c.top, height: c.height }
    }
    marker.value = { left: `${at.x - 1}px`, top: `${at.y}px`, height: `${at.height}px` }
  }

  interface Caret { node: Node, offset: number }

  function caretAt (e: DragEvent): Caret | null {
    if (typeof document.caretPositionFromPoint === 'function') {
      const c = document.caretPositionFromPoint(e.clientX, e.clientY)
      return c ? { node: c.offsetNode, offset: c.offset } : null
    }
    const c = document.caretRangeFromPoint?.(e.clientX, e.clientY)
    return c ? { node: c.startContainer, offset: c.startOffset } : null
  }

  /** Where a drop goes: the selection when it is over it, otherwise the point under it. */
  function underPointer (e: DragEvent): Range | null {
    unmark()
    if (!(e.target instanceof Element) || e.target.closest('.pill')) return null
    const paragraph = e.target.closest<HTMLElement>('[data-paragraph]') ?? e.target.closest('td')?.querySelector<HTMLElement>('[data-paragraph]')
    if (!paragraph) return null
    const here = { part: paragraph.dataset.part ?? '', paragraph: Number(paragraph.dataset.paragraph) }
    let caret = caretAt(e)
    let found = caret && positionOf(caret.node, caret.offset)
    // The caret found can be in a neighbour: the paragraph under the pointer decides.
    if (!found || found.part !== here.part || found.paragraph !== here.paragraph) {
      found = { ...here, at: Number(paragraph.dataset.length) }
      caret = null
    }
    if (inSelection(found)) return state.cursor
    mark(paragraph, caret)
    return point(found)
  }

  function inSelection (p: Point): boolean {
    const s = state.cursor
    return !!s && s.to > s.from && s.part === p.part && s.paragraph === p.paragraph && s.from <= p.at && p.at <= s.to
  }

  function over (e: DragEvent) {
    if (!e.dataTransfer?.types.includes(DRAG_TYPE)) return
    e.preventDefault()
    underPointer(e)
  }

  function drop (e: DragEvent) {
    if (!e.dataTransfer?.types.includes(DRAG_TYPE)) return
    e.preventDefault()
    const range = underPointer(e)
    if (range) editor.place(range)
    state.held = null
    unmark()
  }

  function keys (e: KeyboardEvent) {
    if (e.target !== e.currentTarget || e.altKey) return
    if (/^(?:Arrow(?:Left|Right|Up|Down)|Home|End)$/.test(e.key)) {
      editor.move({ key: e.key, extend: e.shiftKey, word: e.ctrlKey || e.metaKey })
    } else if (e.key === 'Escape') {
      editor.release()
    } else if (e.key === 'Enter') {
      if (editor.confirm()) emit('choose')
    } else {
      return
    }
    e.preventDefault()
  }

  onMounted(() => document.addEventListener('dragend', unmark))
  onBeforeUnmount(() => {
    window.clearTimeout(pending)
    document.removeEventListener('dragend', unmark)
  })
</script>

<template>
  <div
    :id="LETTER_ID"
    aria-describedby="letter-help"
    :aria-label="t('letterEditor.letter')"
    class="letter"
    :class="{ 'letter--placing': state.held }"
    role="application"
    tabindex="0"
    @dragleave.self="unmark"
    @dragover="over"
    @drop="drop"
    @keydown="keys"
    @mouseup="readSelection"
  >
    <section v-for="part in editor.letter.parts" :key="part.name" class="letter__part">
      <h3 class="letter__title">{{ t(`letterEditor.part.${part.kind}`) }}</h3>

      <p v-if="hasFixedHeight(part.blocks)" class="letter__about">{{ t('letterEditor.fixedHeightAbout') }}</p>
      <LetterBlocks :blocks="part.blocks" :part="part.name" />
    </section>

    <span v-if="marker" class="letter__marker" :style="marker" />
  </div>
</template>

<style scoped>
  .letter {
    padding: 1.5rem 2rem;
    line-height: 1.45;
    cursor: text;
    background: rgb(var(--v-theme-surface));
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    border-radius: 4px;
  }

  .letter:focus-visible {
    outline: 2px solid rgb(var(--v-theme-primary));
  }

  .letter--placing {
    cursor: copy;
    border-color: rgb(var(--v-theme-primary));
  }

  .letter__part + .letter__part {
    padding-top: 0.8rem;
    margin-top: 0.8rem;
    border-top: 1px dashed rgba(var(--v-border-color), 0.4);
  }

  .letter__title,
  .letter__about {
    font-size: 0.8rem;
    color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
    cursor: default;
    user-select: none;
  }

  .letter__marker {
    position: fixed;
    z-index: 3;
    width: 3px;
    pointer-events: none;
    background: rgb(var(--v-theme-error));
  }

  @media (width <= 600px) {
    .letter {
      padding: 0.75rem;
    }
  }
</style>
