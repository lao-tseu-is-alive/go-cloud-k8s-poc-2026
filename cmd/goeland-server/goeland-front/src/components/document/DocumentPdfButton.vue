<script setup lang="ts">
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { downloadDocumentPdf } from '@/api/letterClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useAuthStore } from '@/stores/auth'
  import { fileNameWith, MIME_DOCX } from '@/utils/letters'

  // Saves a Word document as PDF (GLD-120): only for a DOCX, and only when the
  // server has a converter. The PDF is made on request and never stored.
  const props = defineProps<{ documentId: string, title?: string, mimeType?: string, versionId?: string }>()
  const { t } = useI18n()
  const { report } = useApiErrors()
  const auth = useAuthStore()
  const busy = ref(false)
  const available = computed(() => auth.pdfConversion && props.mimeType === MIME_DOCX)

  async function download () {
    busy.value = true
    try {
      await downloadDocumentPdf(props.documentId, fileNameWith(props.title ?? '', 'pdf'), props.versionId)
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <v-btn
    v-if="available"
    :loading="busy"
    prepend-icon="mdi-file-pdf-box"
    variant="outlined"
    @click="download"
  >{{ t('letters.pdf') }}</v-btn>
</template>
