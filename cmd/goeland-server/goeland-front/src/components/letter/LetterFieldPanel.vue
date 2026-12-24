<script setup lang="ts">
  import type { LetterField } from '@/api/types'
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { DRAG_TYPE, LETTER_ID, useLetterEditor } from '@/composables/useLetterEditor'
  import { listOf } from '@/utils/letterOutline'

  // The fields a letter may hold (GLD-120), grouped by what they describe: a
  // click takes one, or places it when a text or an insertion point is already chosen; it can also
  // be dragged. The labels come from the server, in French like the letters.
  const { t } = useI18n()
  const editor = useLetterEditor()
  const { state } = editor
  const query = ref('')

  interface Group { title: string, list: boolean, fields: LetterField[] }

  /** "Requérant : nom" belongs to "Requérant"; a label without group goes to the first one. */
  function titleOf (f: LetterField): string {
    const [group, name] = (f.label ?? '').split(' : ')
    return name ? group ?? '' : t('letterEditor.letterFields')
  }

  const groups = computed(() => {
    const wanted = query.value.trim().toLocaleLowerCase()
    const out: Group[] = []
    for (const f of editor.fields) {
      if (f.isList || !(f.label ?? '').toLocaleLowerCase().includes(wanted)) continue
      const title = titleOf(f)
      let group = out.find(g => g.title === title)
      if (!group) {
        group = { title, list: !!listOf(f.code), fields: [] }
        out.push(group)
      }
      group.fields.push(f)
    }
    return out
  })

  const isHeld = (f: LetterField) => !!state.held && 'field' in state.held && state.held.field === f.code
  const nameOf = (f: LetterField) => (f.label ?? f.code).split(' : ').at(-1)

  function drag (e: DragEvent, f: LetterField) {
    e.dataTransfer?.setData(DRAG_TYPE, 'field')
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copyMove'
    state.held = { field: f.code }
  }

  function choose (f: LetterField) {
    editor.hold({ field: f.code })
    document.querySelector<HTMLElement>(`#${LETTER_ID}`)?.focus({ preventScroll: true })
  }
</script>

<template>
  <div>
    <v-text-field
      v-model="query"
      class="mb-2"
      clearable
      density="compact"
      hide-details
      :label="t('letterEditor.searchField')"
      prepend-inner-icon="mdi-magnify"
      @click:clear="query = ''"
    />

    <section v-for="g in groups" :key="g.title" class="mb-4">
      <h3 class="text-subtitle-2">{{ g.title }}</h3>
      <p v-if="g.list" class="text-caption text-medium-emphasis">{{ t('letterEditor.listHint') }}</p>

      <button
        v-for="f in g.fields"
        :key="f.code"
        :aria-pressed="isHeld(f)"
        class="field"
        :class="{ 'field--held': isHeld(f) }"
        draggable="true"
        type="button"
        @click="choose(f)"
        @dragend="state.held = null"
        @dragstart="drag($event, f)"
        @keydown.esc="editor.release()"
      >
        <span class="field__name">{{ nameOf(f) }}</span>
        <span v-if="editor.count(f.code)" class="field__tag field__tag--placed">{{ t('letterEditor.placed', { n: editor.count(f.code) }) }}</span>
        <span v-if="!f.isRequired" class="field__tag">{{ t('letterEditor.optional') }}</span>
        <span class="field__sample">{{ f.sample }}</span>
      </button>
    </section>
  </div>
</template>

<style scoped>
  .field {
    display: block;
    width: 100%;
    padding: 0.3rem 0.6rem;
    margin-top: 0.3rem;
    text-align: left;
    cursor: grab;
    background: rgb(var(--v-theme-surface));
    border: 1px solid rgba(var(--v-border-color), 0.25);
    border-radius: 6px;
  }

  .field:hover,
  .field:focus-visible,
  .field--held {
    border-color: rgb(var(--v-theme-primary));
  }

  .field:focus-visible {
    outline: 2px solid rgb(var(--v-theme-primary));
  }

  .field--held {
    background: rgba(var(--v-theme-primary), 0.12);
  }

  .field__name {
    font-size: 0.9rem;
    font-weight: 500;
  }

  .field__tag {
    float: right;
    margin-left: 0.4rem;
    font-size: 0.72rem;
    color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
  }

  .field__tag--placed {
    font-weight: 600;
    color: rgb(var(--v-theme-success));
  }

  .field__sample {
    display: block;
    overflow: hidden;
    font-size: 0.78rem;
    color: rgba(var(--v-theme-on-surface), var(--v-medium-emphasis-opacity));
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
