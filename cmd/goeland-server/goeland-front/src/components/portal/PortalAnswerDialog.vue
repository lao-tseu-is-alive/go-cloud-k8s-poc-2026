<script setup lang="ts">
  import type { PortalAttachment, PortalEntry, PortalRequestDetail } from '@/api/types'
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { answerMyRequest, uploadPortalFile } from '@/api/citizenPortalClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'

  // The citizen's answer to a request for more information (GLD-086): a text
  // and up to MAX_FILES files, uploaded first, then sent in one answer that the
  // service finds locked in the case's timeline.
  const props = defineProps<{ caseId: string, entry: PortalEntry }>()
  const emit = defineEmits<{ answered: [detail: PortalRequestDetail], close: [] }>()
  const { t } = useI18n()
  const ui = useUiStore()
  const { toMessage } = useApiErrors()

  const MAX_TEXT = 8000
  const MAX_FILES = 10
  const open = ref(true)
  const text = ref('')
  const files = ref<File[]>([])
  const sending = ref(false)
  const error = ref('')

  const tooManyFiles = computed(() => files.value.length > MAX_FILES)
  const canSend = computed(() => text.value.trim() !== '' && text.value.length <= MAX_TEXT && !tooManyFiles.value && !sending.value)

  function close () {
    open.value = false
    emit('close')
  }

  async function send () {
    if (!canSend.value) {
      return
    }
    sending.value = true
    error.value = ''
    try {
      const attachments: PortalAttachment[] = []
      for (const file of files.value) {
        const uploaded = await uploadPortalFile(file)
        attachments.push({ contentBlobId: uploaded.contentBlobId, title: uploaded.filename || file.name })
      }
      const detail = await answerMyRequest(props.caseId, { requestEntryId: props.entry.id, text: text.value.trim(), attachments })
      ui.notify(t('portal.answer.sent'), 'success')
      emit('answered', detail)
      open.value = false
    } catch (error_) {
      error.value = `${t('portal.answer.failed')} ${toMessage(error_)}`
    } finally {
      sending.value = false
    }
  }
</script>

<template>
  <v-dialog v-model="open" max-width="640" :persistent="sending" @after-leave="emit('close')">
    <v-card>
      <v-card-title class="text-wrap">{{ t('portal.answer.title', { title: entry.title }) }}</v-card-title>

      <v-card-text>
        <p v-if="entry.body" class="text-body-2 text-medium-emphasis mb-4 asked">{{ entry.body }}</p>

        <v-textarea
          v-model="text"
          auto-grow
          autofocus
          :counter="MAX_TEXT"
          :disabled="sending"
          :label="t('portal.answer.text')"
          rows="4"
        />

        <v-file-input
          v-model="files"
          chips
          :disabled="sending"
          :error-messages="tooManyFiles ? t('portal.answer.tooManyFiles', { max: MAX_FILES }) : undefined"
          :hint="t('portal.answer.filesHint', { max: MAX_FILES })"
          :label="t('portal.answer.files')"
          multiple
          persistent-hint
          prepend-icon="mdi-paperclip"
        />

        <v-alert class="mt-4" density="compact" type="info" variant="tonal">{{ t('portal.answer.notice') }}</v-alert>

        <v-alert
          v-if="error"
          class="mt-2"
          density="compact"
          type="error"
          variant="tonal"
        >{{ error }}</v-alert>
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn :disabled="sending" variant="text" @click="close">{{ t('portal.answer.cancel') }}</v-btn>

        <v-btn
          color="primary"
          :disabled="!canSend"
          :loading="sending"
          prepend-icon="mdi-send"
          variant="flat"
          @click="send"
        >
          {{ t('portal.answer.send') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<style scoped>
  .asked {
    white-space: pre-line;
  }
</style>
