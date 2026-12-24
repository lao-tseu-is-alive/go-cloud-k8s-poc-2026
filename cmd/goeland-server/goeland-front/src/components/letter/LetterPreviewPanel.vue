<script setup lang="ts">
  import type { LetterPreviewSample } from '@/api/types'
  import { onBeforeUnmount, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { type LetterSource, previewLetter } from '@/api/letterClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useLetterEditor } from '@/composables/useLetterEditor'
  import { useAuthStore } from '@/stores/auth'

  // The letter filled with invented values before it is saved (GLD-120): the
  // PDF when the server converts, otherwise the Word document to open. The long
  // sample shows what overflows.
  const props = defineProps<{ source: LetterSource }>()
  const { t } = useI18n()
  const { toMessage } = useApiErrors()
  const auth = useAuthStore()
  const editor = useLetterEditor()

  const sample = ref<LetterPreviewSample>('LETTER_PREVIEW_SAMPLE_STANDARD')
  const url = ref('')
  const busy = ref(false)
  const failure = ref('')
  // Answers of an older request (another sample chosen meanwhile) are dropped.
  let request = 0

  function release () {
    if (url.value) URL.revokeObjectURL(url.value)
    url.value = ''
  }

  async function load () {
    if (editor.state.placements.length === 0) return
    const mine = ++request
    busy.value = true
    failure.value = ''
    release()
    try {
      const blob = await previewLetter(props.source, editor.state.placements, sample.value, auth.pdfConversion)
      if (mine === request) url.value = URL.createObjectURL(blob)
    } catch (error) {
      if (mine === request) failure.value = toMessage(error)
    } finally {
      if (mine === request) busy.value = false
    }
  }

  watch(sample, load, { immediate: true })
  onBeforeUnmount(() => {
    request++
    release()
  })
</script>

<template>
  <v-alert v-if="editor.state.placements.length === 0" type="info" variant="tonal">{{ t('letterEditor.placeOne') }}</v-alert>

  <div v-else>
    <div class="d-flex flex-wrap align-center ga-4 mb-3">
      <v-btn-toggle
        v-model="sample"
        color="primary"
        density="compact"
        mandatory
        variant="outlined"
      >
        <v-btn value="LETTER_PREVIEW_SAMPLE_STANDARD">{{ t('letterEditor.preview.standard') }}</v-btn>
        <v-btn value="LETTER_PREVIEW_SAMPLE_LONG">{{ t('letterEditor.preview.long') }}</v-btn>
      </v-btn-toggle>

      <span class="text-body-2 text-medium-emphasis">{{ t('letterEditor.preview.hint') }}</span>
    </div>

    <v-progress-linear v-if="busy" color="primary" indeterminate />
    <v-alert v-if="failure" type="error" variant="tonal">{{ failure }}</v-alert>

    <iframe v-if="url && auth.pdfConversion" class="preview" :src="url" :title="t('letterEditor.preview.title')" />

    <v-btn
      v-else-if="url"
      color="primary"
      :download="`${t('letterEditor.preview.title')}.docx`"
      :href="url"
      prepend-icon="mdi-download"
      variant="flat"
    >{{ t('letters.word') }}</v-btn>
  </div>
</template>

<style scoped>
  .preview {
    display: block;
    width: 100%;
    height: calc(100vh - 14rem);
    min-height: 24rem;
    border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
    border-radius: 4px;
  }
</style>
