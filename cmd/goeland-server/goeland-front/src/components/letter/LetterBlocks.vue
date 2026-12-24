<script setup lang="ts">
  import type { Block } from '@/utils/letterOutline'
  import { useI18n } from 'vue-i18n'
  import LetterParagraphView from '@/components/letter/LetterParagraphView.vue'
  import { useLetterEditor } from '@/composables/useLetterEditor'

  // The paragraphs and tables of a part of the letter (GLD-120), nested tables
  // included. A row repeated for a list is outlined, its example rows struck.
  defineProps<{ part: string, blocks: Block[] }>()
  const { t } = useI18n()
  const editor = useLetterEditor()
</script>

<template>
  <template v-for="(b, i) in blocks" :key="i">
    <LetterParagraphView v-if="b.paragraph" :paragraph="b.paragraph" />

    <table v-else class="letter-table">
      <tbody>
        <template v-for="row in b.rows" :key="row.index">
          <tr v-if="editor.repeatAt(part, row.index)" class="note">
            <td :colspan="row.cells.reduce((n, c) => n + c.columns, 0)">
              {{ t('letterEditor.repeatedRow', { list: editor.labelOf(editor.repeatAt(part, row.index)?.list ?? '') }) }}
            </td>
          </tr>

          <tr
            :class="{ repeated: editor.repeatAt(part, row.index), sample: editor.isSample(part, row.index) }"
            :title="editor.isSample(part, row.index) ? t('letterEditor.sampleRow') : undefined"
          >
            <td v-for="(cell, j) in row.cells" :key="j" :colspan="cell.columns">
              <LetterBlocks :blocks="cell.blocks" :part="part" />
            </td>
          </tr>
        </template>
      </tbody>
    </table>
  </template>
</template>

<style scoped>
  .letter-table {
    width: 100%;
    margin: 0.3rem 0;
    border-collapse: collapse;
  }

  .letter-table td {
    padding: 0.1rem 0.25rem;
    vertical-align: top;
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
  }

  .letter-table .note > td {
    font-size: 0.75rem;
    font-weight: 600;
    color: rgb(var(--v-theme-primary));
    user-select: none;
    border: 0;
  }

  .letter-table .repeated > td {
    background: rgba(var(--v-theme-primary), 0.08);
    border-color: rgb(var(--v-theme-primary));
  }

  .letter-table .sample > td {
    text-decoration: line-through;
    opacity: 0.5;
  }
</style>
