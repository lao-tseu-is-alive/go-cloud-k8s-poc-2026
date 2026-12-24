<script setup lang="ts">
  import { computed } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { DRAG_TYPE, LETTER_ID, useLetterEditor } from '@/composables/useLetterEditor'
  import { drawnPieces, inParagraph, type Paragraph } from '@/utils/letterOutline'

  // One paragraph of the letter being prepared (GLD-120): its text, the fields
  // as pills, the selection and the caret. The data-* attributes are read back
  // by positionOf (utils/letterOutline.ts).
  const props = defineProps<{ paragraph: Paragraph }>()
  const { t } = useI18n()
  const editor = useLetterEditor()
  const { state } = editor

  const here = computed(() => ({ part: props.paragraph.part, paragraph: props.paragraph.index }))
  const pieces = computed(() => drawnPieces(props.paragraph, {
    placements: state.placements.map((p, index) => ({ ...p, index })).filter(p => inParagraph(p, here.value)),
    flags: editor.checks.value.filter(c => inParagraph(c, here.value)),
    cursor: state.cursor && inParagraph(state.cursor, here.value) ? state.cursor : null,
  }))
  const lockText = computed(() => props.paragraph.lock ? t(`letterEditor.lock.${props.paragraph.lock}`) : undefined)

  const labelAt = (index = -1) => editor.labelOf(state.placements[index]?.fieldCode ?? '')
  const isHeld = (index = -1) => !!state.held && 'placement' in state.held && state.held.placement === index

  function drag (e: DragEvent, index = -1) {
    e.dataTransfer?.setData(DRAG_TYPE, 'field')
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
    state.held = { placement: index }
  }

  function keys (e: KeyboardEvent, index = -1) {
    if (e.key === 'Delete' || e.key === 'Backspace') editor.remove(index)
    else if (e.key === 'Enter' || e.key === ' ') editor.hold({ placement: index })
    else return
    e.preventDefault()
    e.stopPropagation()
    document.querySelector<HTMLElement>(`#${LETTER_ID}`)?.focus()
  }

  /** A tab is drawn by a sign; a line break is a real one. */
  function lockedText (text: string): string {
    return text === '\t' ? '⇥' : text
  }
</script>

<template>
  <p
    class="paragraph"
    :class="{ 'paragraph--locked': paragraph.lock, 'paragraph--fixed': paragraph.fixedHeight && paragraph.text.length > 0 }"
    :data-length="paragraph.text.length"
    :data-paragraph="paragraph.index"
    :data-part="paragraph.part"
    :title="lockText"
  >
    <template v-for="(p, i) in pieces" :key="i">
      <span v-if="p.kind === 'caret'" class="caret" :data-from="p.from" />

      <span
        v-else-if="p.kind === 'field'"
        :aria-label="t('letterEditor.pill', { field: labelAt(p.placement) })"
        class="pill"
        :class="{ 'pill--warn': paragraph.fixedHeight, 'pill--held': isHeld(p.placement) }"
        :data-from="p.from"
        :data-placement="p.placement"
        draggable="true"
        role="button"
        tabindex="0"
        :title="p.text ? t('letterEditor.replaces', { text: p.text }) : t('letterEditor.insertedField')"
        @dragend="state.held = null"
        @dragstart="drag($event, p.placement)"
        @keydown="keys($event, p.placement)"
      >{{ labelAt(p.placement) }}<button
        :aria-label="t('letterEditor.removeField')"
        class="pill__remove"
        tabindex="-1"
        :title="t('letterEditor.removeField')"
        type="button"
        @click.stop="editor.remove(p.placement ?? -1)"
      >×</button></span>

      <br v-else-if="p.lock && p.text === '\n'">
      <span v-else-if="p.lock" class="locked" :data-from="p.from" :title="t(`letterEditor.lock.${p.lock}`)">{{ lockedText(p.text) }}</span>
      <span v-else :class="{ bold: p.bold, italic: p.italic, selected: p.selected, flagged: p.flagged }" :data-from="p.from">{{ p.text }}</span>
    </template>

    <span v-if="paragraph.hasImage" class="image">{{ t('letterEditor.image') }}</span>
  </p>
</template>

<style scoped>
  .paragraph {
    min-height: 1.45em;
    padding: 0.1rem 0.2rem;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .paragraph:hover {
    background: rgba(var(--v-theme-on-surface), 0.03);
  }

  .paragraph--fixed {
    background: repeating-linear-gradient(135deg, rgba(var(--v-theme-warning), 0.1) 0 8px, transparent 8px 16px);
  }

  .paragraph--locked,
  .locked,
  .image {
    color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
    background: rgba(var(--v-theme-on-surface), 0.07);
  }

  .paragraph--locked {
    cursor: not-allowed;
  }

  .image {
    display: inline-block;
    padding: 0.3rem 0.8rem;
    font-size: 0.78rem;
    border-radius: 4px;
    user-select: none;
  }

  .bold {
    font-weight: 700;
  }

  .italic {
    font-style: italic;
  }

  .flagged {
    text-decoration: underline wavy rgb(var(--v-theme-warning));
    text-underline-offset: 3px;
  }

  .selected {
    background: rgba(var(--v-theme-warning), 0.45);
  }

  .caret {
    position: relative;
  }

  .caret::before {
    position: absolute;
    top: -0.1em;
    left: -1px;
    width: 2px;
    height: 1.3em;
    content: '';
    background: currentColor;
  }

  .pill {
    display: inline-flex;
    align-items: center;
    padding: 0 0.2em 0 0.6em;
    font-size: 0.88em;
    font-weight: 600;
    color: rgb(var(--v-theme-primary));
    white-space: normal;
    cursor: grab;
    user-select: none;
    background: rgb(var(--v-theme-surface));
    border: 1.5px solid currentColor;
    border-radius: 1em;
  }

  .pill:focus-visible {
    outline: 3px solid rgb(var(--v-theme-warning));
  }

  .pill--warn {
    border-style: dashed;
  }

  .pill--held {
    opacity: 0.5;
  }

  .pill__remove {
    padding: 0 0.3em;
    line-height: 1;
    color: inherit;
    cursor: pointer;
    background: none;
    border: 0;
  }
</style>
