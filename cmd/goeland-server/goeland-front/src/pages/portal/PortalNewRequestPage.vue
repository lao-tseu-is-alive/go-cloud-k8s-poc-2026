<script setup lang="ts">
  import type { PortalAttachment, PortalCaseType } from '@/api/types'
  import { computed, onMounted, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useRouter } from 'vue-router'
  import { fileRequest, listPortalCaseTypes, uploadPortalFile } from '@/api/citizenPortalClient'
  import { ApiError } from '@/api/client'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'
  import { PORTAL_HOME } from '@/utils/portalRoutes'

  // « Nouvelle demande » (GLD-101): the citizen picks a kind of request the
  // portal offers (its help says what to describe), writes a subject and a
  // text, adds up to MAX_FILES files, uploaded first, then files it in one
  // call; the new request opens with its acknowledgement.
  const { t } = useI18n()
  const router = useRouter()
  const ui = useUiStore()
  const { toMessage } = useApiErrors()

  const MAX_TITLE = 200
  const MAX_TEXT = 8000
  const MAX_FILES = 10
  const types = ref<PortalCaseType[]>([])
  const loading = ref(true)
  const failed = ref(false)
  const typeCode = ref<string | null>(null)
  const title = ref('')
  const text = ref('')
  const files = ref<File[]>([])
  const sending = ref(false)
  const error = ref('')

  const chosen = computed(() => types.value.find(c => c.code === typeCode.value))
  const tooManyFiles = computed(() => files.value.length > MAX_FILES)
  const filled = computed(() => title.value.trim() !== '' && text.value.trim() !== '')
  const withinLimits = computed(() => title.value.length <= MAX_TITLE && text.value.length <= MAX_TEXT && !tooManyFiles.value)
  const canSend = computed(() => chosen.value !== undefined && filled.value && withinLimits.value && !sending.value)

  async function uploadAll (): Promise<PortalAttachment[]> {
    const attachments: PortalAttachment[] = []
    for (const file of files.value) {
      const uploaded = await uploadPortalFile(file)
      attachments.push({ contentBlobId: uploaded.contentBlobId, title: uploaded.filename || file.name })
    }
    return attachments
  }

  function failure (err: unknown): string {
    if (err instanceof ApiError && err.code === 'resource_exhausted') {
      return t('portal.file.tooMany')
    }
    return `${t('portal.file.failed')} ${toMessage(err)}`
  }

  async function send () {
    if (!canSend.value || !chosen.value) {
      return
    }
    sending.value = true
    error.value = ''
    try {
      const attachments = await uploadAll()
      const detail = await fileRequest({ caseTypeCode: chosen.value.code, title: title.value.trim(), text: text.value.trim(), attachments })
      ui.notify(t('portal.file.sent'), 'success')
      const id = detail.request?.caseId
      await router.push(id ? `${PORTAL_HOME}/demandes/${encodeURIComponent(id)}` : PORTAL_HOME)
    } catch (error_) {
      error.value = failure(error_)
    } finally {
      sending.value = false
    }
  }

  onMounted(async () => {
    try {
      types.value = await listPortalCaseTypes()
      if (types.value.length === 1) {
        typeCode.value = types.value[0]?.code ?? null
      }
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  })
</script>

<template>
  <v-container class="portal-page">
    <v-btn class="mb-2 px-0" prepend-icon="mdi-arrow-left" :to="PORTAL_HOME" variant="text">{{ t('portal.back') }}</v-btn>

    <h1 class="text-h5 mb-1">{{ t('portal.file.title') }}</h1>
    <p class="text-body-2 text-medium-emphasis mb-4">{{ t('portal.file.intro') }}</p>

    <v-progress-linear v-if="loading" color="primary" indeterminate />

    <v-alert v-else-if="failed" type="error" variant="tonal">{{ t('portal.file.loadFailed') }}</v-alert>

    <v-alert v-else-if="types.length === 0" type="info" variant="tonal">{{ t('portal.file.none') }}</v-alert>

    <v-form v-else @submit.prevent="send">
      <h2 class="text-subtitle-1 font-weight-medium mb-1">{{ t('portal.file.kind') }}</h2>

      <v-radio-group v-model="typeCode" :disabled="sending" hide-details>
        <v-radio v-for="c in types" :key="c.code" :label="c.label || c.code" :value="c.code" />
      </v-radio-group>

      <v-alert
        v-if="chosen?.help"
        class="mt-2 help"
        density="compact"
        icon="mdi-information-outline"
        type="info"
        variant="tonal"
      >{{ chosen.help }}</v-alert>

      <template v-if="chosen">
        <v-text-field
          v-model="title"
          class="mt-4"
          :counter="MAX_TITLE"
          :disabled="sending"
          :hint="t('portal.file.subjectHint')"
          :label="t('portal.file.subject')"
          persistent-hint
        />

        <v-textarea
          v-model="text"
          auto-grow
          class="mt-2"
          :counter="MAX_TEXT"
          :disabled="sending"
          :label="t('portal.file.text')"
          rows="6"
        />

        <v-file-input
          v-model="files"
          chips
          :disabled="sending"
          :error-messages="tooManyFiles ? t('portal.answer.tooManyFiles', { max: MAX_FILES }) : undefined"
          :hint="t('portal.file.filesHint', { max: MAX_FILES })"
          :label="t('portal.answer.files')"
          multiple
          persistent-hint
          prepend-icon="mdi-paperclip"
        />

        <v-alert class="mt-4" density="compact" type="info" variant="tonal">{{ t('portal.file.notice') }}</v-alert>

        <v-alert
          v-if="error"
          class="mt-2"
          density="compact"
          type="error"
          variant="tonal"
        >{{ error }}</v-alert>

        <div class="d-flex justify-end ga-2 mt-4">
          <v-btn :disabled="sending" :to="PORTAL_HOME" variant="text">{{ t('portal.answer.cancel') }}</v-btn>

          <v-btn
            color="primary"
            :disabled="!canSend"
            :loading="sending"
            prepend-icon="mdi-send"
            type="submit"
            variant="flat"
          >
            {{ t('portal.file.send') }}
          </v-btn>
        </div>
      </template>
    </v-form>
  </v-container>
</template>

<style scoped>
  .portal-page {
    max-width: 760px;
  }

  .help {
    white-space: pre-line;
  }
</style>
