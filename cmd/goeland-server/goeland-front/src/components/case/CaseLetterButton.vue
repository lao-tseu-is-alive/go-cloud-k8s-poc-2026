<script setup lang="ts">
  import type { GoDocument, LetterField, LetterNotice, LetterTemplate } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { ApiError } from '@/api/client'
  import { downloadDocumentBlob } from '@/api/documentClient'
  import { generateLetter, listLetterFields, listLetterTemplates } from '@/api/letterClient'
  import DocumentPdfButton from '@/components/document/DocumentPdfButton.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { fileNameWith, MIME_DOCX, missingFieldLabels, noticeLabels } from '@/utils/letters'
  import { maxLength } from '@/utils/validation'

  // « Produire une lettre » on the case page (GLD-120): choose a template of
  // the case's type, and the server deposits the filled letter on the case as a
  // draft document. The dialog then shows what to check before sending it, or
  // names the values the case lacks. Hidden when the type has no template.
  const props = defineProps<{ caseId: string, caseTypeCode?: string }>()
  const emit = defineEmits<{ created: [] }>()
  const { t } = useI18n()
  const { report, toMessage } = useApiErrors()

  const templates = ref<LetterTemplate[]>([])
  const fields = ref<LetterField[]>([])
  const open = ref(false)
  const templateId = ref<string | null>(null)
  const title = ref('')
  const busy = ref(false)
  const downloading = ref(false)
  const failure = ref('')
  const missing = ref<string[]>([])
  const letter = ref<GoDocument | null>(null)
  const notices = ref<LetterNotice[]>([])

  const template = computed(() => templates.value.find(x => x.id === templateId.value))
  const titleValid = computed(() => title.value.trim().length <= 500)
  const emptyFields = computed(() => noticeLabels(notices.value, 'LETTER_NOTICE_KIND_EMPTY', fields.value))
  const severalFields = computed(() => noticeLabels(notices.value, 'LETTER_NOTICE_KIND_SEVERAL', fields.value))

  async function load () {
    templates.value = []
    const code = props.caseTypeCode
    if (!code) return
    try {
      const found = await listLetterTemplates(code)
      if (code === props.caseTypeCode) templates.value = found
    } catch (error) {
      report(error)
    }
  }

  function start () {
    templateId.value = templates.value.length === 1 ? templates.value[0]?.id ?? null : null
    title.value = ''
    letter.value = null
    notices.value = []
    clearFailure()
    open.value = true
  }

  function clearFailure () {
    failure.value = ''
    missing.value = []
  }

  async function produce () {
    if (!template.value || !titleValid.value || busy.value) return
    busy.value = true
    clearFailure()
    try {
      if (fields.value.length === 0) fields.value = await listLetterFields()
      const res = await generateLetter(props.caseId, template.value.id, title.value.trim())
      letter.value = res.document ?? null
      notices.value = res.notices ?? []
      emit('created')
    } catch (error) {
      if (error instanceof ApiError && error.code === 'failed_precondition') {
        missing.value = missingFieldLabels(error.message, fields.value)
      }
      failure.value = toMessage(error)
    } finally {
      busy.value = false
    }
  }

  async function download () {
    const doc = letter.value
    if (!doc) return
    downloading.value = true
    try {
      await downloadDocumentBlob(doc.subjectRef?.id ?? '', fileNameWith(doc.title ?? '', 'docx'))
    } catch (error) {
      report(error)
    } finally {
      downloading.value = false
    }
  }

  watch(templateId, clearFailure)
  watch(() => props.caseTypeCode, load, { immediate: true })
</script>

<template>
  <v-btn v-if="templates.length > 0" prepend-icon="mdi-file-word-outline" variant="outlined" @click="start">{{ t('letters.produce') }}</v-btn>

  <v-dialog v-model="open" max-width="560" :persistent="busy">
    <v-card v-if="letter">
      <v-card-title>{{ t('letters.ready') }}</v-card-title>

      <v-card-text>
        <p class="mb-3">
          {{ t('letters.readyHint') }}
          <router-link :to="`/documents/${letter.subjectRef?.id}`">{{ letter.title }}</router-link>
        </p>

        <v-alert
          v-if="emptyFields.length > 0"
          class="mb-3"
          density="compact"
          type="warning"
          variant="tonal"
        >
          {{ t('letters.emptyFields') }}
          <ul class="ms-4"><li v-for="label in emptyFields" :key="label">{{ label }}</li></ul>
        </v-alert>

        <v-alert
          v-if="severalFields.length > 0"
          class="mb-3"
          density="compact"
          type="warning"
          variant="tonal"
        >
          {{ t('letters.severalFields') }}
          <ul class="ms-4"><li v-for="label in severalFields" :key="label">{{ label }}</li></ul>
        </v-alert>

        <div class="d-flex flex-wrap ga-2">
          <v-btn
            color="primary"
            :loading="downloading"
            prepend-icon="mdi-download"
            variant="flat"
            @click="download"
          >{{ t('letters.word') }}</v-btn>

          <DocumentPdfButton :document-id="letter.subjectRef?.id ?? ''" :mime-type="MIME_DOCX" :title="letter.title" />
        </div>
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn variant="text" @click="open = false">{{ t('actions.common.close') }}</v-btn>
      </v-card-actions>
    </v-card>

    <v-card v-else>
      <v-form @submit.prevent="produce">
        <v-card-title>{{ t('letters.produce') }}</v-card-title>

        <v-card-text>
          <p class="text-body-2 text-medium-emphasis mb-3">{{ t('letters.hint') }}</p>

          <v-select
            v-model="templateId"
            :hint="template?.description"
            item-title="name"
            item-value="id"
            :items="templates"
            :label="t('letters.template')"
            persistent-hint
          />

          <v-text-field
            v-model="title"
            class="mt-2"
            :label="t('letters.title')"
            persistent-placeholder
            :placeholder="template?.name"
            :rules="[maxLength(t, 500)]"
          />

          <v-alert v-if="missing.length > 0" density="compact" type="error" variant="tonal">
            {{ t('letters.missing') }}
            <ul class="ms-4"><li v-for="label in missing" :key="label">{{ label }}</li></ul>
          </v-alert>

          <v-alert v-else-if="failure" density="compact" type="error" variant="tonal">{{ failure }}</v-alert>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn :disabled="busy" variant="text" @click="open = false">{{ t('actions.common.cancel') }}</v-btn>

          <v-btn
            color="primary"
            :disabled="!template || !titleValid"
            :loading="busy"
            type="submit"
            variant="flat"
          >{{ t('letters.submit') }}</v-btn>
        </v-card-actions>
      </v-form>
    </v-card>
  </v-dialog>
</template>
