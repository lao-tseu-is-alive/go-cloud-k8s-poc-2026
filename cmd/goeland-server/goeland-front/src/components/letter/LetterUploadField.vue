<script setup lang="ts">
  import { ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { uploadDocumentFile } from '@/api/documentClient'
  import { useApiErrors } from '@/composables/useApiErrors'

  // Uploads a Word letter (GLD-120). Only DOCX is read: another format is named
  // before it is sent, with what to do.
  const props = defineProps<{ label: string }>()
  const emit = defineEmits<{ uploaded: [contentBlobId: string] }>()
  const { t } = useI18n()
  const { toMessage } = useApiErrors()
  const file = ref<File | null>(null)
  const busy = ref(false)
  const failure = ref('')

  async function send (chosen: File | File[] | null) {
    const letter = Array.isArray(chosen) ? chosen[0] : chosen
    failure.value = ''
    if (!letter) return
    if (!letter.name.toLowerCase().endsWith('.docx')) {
      failure.value = t('letterTemplates.notDocx')
      return
    }
    busy.value = true
    try {
      const { contentBlobId } = await uploadDocumentFile(letter)
      file.value = null
      emit('uploaded', contentBlobId)
    } catch (error) {
      failure.value = toMessage(error)
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <v-file-input
    v-model="file"
    accept=".docx"
    :disabled="busy"
    :error-messages="failure || undefined"
    :label="props.label"
    :loading="busy"
    prepend-icon="mdi-file-word-outline"
    @update:model-value="send"
  />
</template>
