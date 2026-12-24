<script setup lang="ts">
  import type { FixedValue } from '@/utils/letterChecks'
  import { nextTick, onBeforeUnmount, onMounted } from 'vue'
  import { useI18n } from 'vue-i18n'
  import LetterCheckList from '@/components/letter/LetterCheckList.vue'
  import LetterFieldPanel from '@/components/letter/LetterFieldPanel.vue'
  import LetterView from '@/components/letter/LetterView.vue'
  import { LETTER_ID, useLetterEditor } from '@/composables/useLetterEditor'
  import { inParagraph } from '@/utils/letterOutline'

  // The three columns placing the fields (GLD-120): the fields, the letter with
  // what just happened, and what to check before saving.
  const { t } = useI18n()
  const editor = useLetterEditor()
  const { state, past, checks, cut } = editor

  async function chooseField () {
    await nextTick()
    document.querySelector<HTMLElement>('.letter-fields .field')?.focus()
  }

  /** Selects a value in the letter: the next field chosen replaces it. */
  async function select (value: FixedValue) {
    editor.setCursor({ part: value.part, paragraph: value.paragraph, from: value.from, to: value.to })
    await nextTick()
    const letter = document.querySelector<HTMLElement>(`#${LETTER_ID}`)
    letter?.focus({ preventScroll: true })
    const shown = [...letter?.querySelectorAll<HTMLElement>('[data-paragraph]') ?? []]
      .find(p => inParagraph({ part: p.dataset.part ?? '', paragraph: Number(p.dataset.paragraph) }, value))
    shown?.scrollIntoView({ block: 'center' })
  }

  function shortcut (e: KeyboardEvent) {
    const typing = e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement
    if ((e.ctrlKey || e.metaKey) && e.key === 'z' && !typing) {
      e.preventDefault()
      editor.undo()
    }
  }
  onMounted(() => window.addEventListener('keydown', shortcut))
  onBeforeUnmount(() => window.removeEventListener('keydown', shortcut))
</script>

<template>
  <div class="workspace">
    <aside class="workspace__side letter-fields">
      <LetterFieldPanel />
    </aside>

    <div>
      <v-alert v-if="state.placements.length === 0" class="mb-3" type="info" variant="tonal">
        <strong>{{ t('letterEditor.guide.title') }}</strong>

        <ol class="ms-4 mt-1">
          <li>{{ t('letterEditor.guide.select') }}</li>
          <li>{{ t('letterEditor.guide.choose') }}</li>
          <li>{{ t('letterEditor.guide.preview') }}</li>
        </ol>
      </v-alert>

      <p id="letter-help" class="text-caption text-medium-emphasis mb-2">{{ t('letterEditor.help') }}</p>

      <div class="status" :class="{ 'status--problem': state.problem }">
        <span aria-live="polite" role="status">{{ state.message || t('letterEditor.ready') }}</span>

        <v-btn
          v-if="past.length > 0"
          prepend-icon="mdi-arrow-u-left-top"
          size="small"
          variant="text"
          @click="editor.undo()"
        >{{ t('letterEditor.undo') }}</v-btn>
      </div>

      <LetterView @choose="chooseField" />
    </div>

    <aside class="workspace__side">
      <h3 class="text-subtitle-1 mb-2">{{ t('letterEditor.checks.title') }}</h3>

      <v-alert
        v-if="cut.length > 0"
        class="mb-3"
        density="compact"
        type="warning"
        variant="tonal"
      >
        {{ t('letterEditor.fixedHeight') }}
        <ul class="ms-4"><li v-for="label in cut" :key="label">{{ label }}</li></ul>
      </v-alert>

      <p class="text-body-2 text-medium-emphasis mb-3">{{ checks.length > 0 ? t('letterEditor.checks.intro') : t('letterEditor.checks.none') }}</p>
      <LetterCheckList :checks="checks" selectable @select="select" />
    </aside>
  </div>
</template>

<style scoped>
  .workspace {
    display: grid;
    grid-template-columns: 16rem minmax(0, 1fr) 16rem;
    gap: 1rem;
    align-items: start;
  }

  .workspace__side {
    position: sticky;
    top: 72px;
    max-height: calc(100vh - 88px);
    padding: 2px;
    overflow: auto;
  }

  .status {
    position: sticky;
    top: 68px;
    z-index: 2;
    display: flex;
    gap: 1rem;
    align-items: center;
    justify-content: space-between;
    min-height: 2.75rem;
    padding: 0.3rem 0.8rem;
    margin-bottom: 0.5rem;
    font-size: 0.9rem;
    background: rgb(var(--v-theme-surface));
    border: 1px solid rgba(var(--v-border-color), 0.25);
    border-radius: 6px;
  }

  .status--problem {
    border-color: rgb(var(--v-theme-warning));
    border-left-width: 6px;
  }

  @media (width <= 1100px) {
    .workspace {
      grid-template-columns: 14rem minmax(0, 1fr);
    }

    .workspace__side:last-child {
      position: static;
      grid-column: 1 / -1;
      max-height: none;
    }
  }

  @media (width <= 700px) {
    .workspace {
      grid-template-columns: minmax(0, 1fr);
    }

    .workspace__side {
      position: static;
      max-height: 40vh;
    }
  }
</style>
