<script setup lang="ts">
  import type { CaseType, LetterTemplate } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listCaseTypes } from '@/api/caseClient'
  import { addLetterTemplateVersion, createLetterTemplate } from '@/api/letterClient'
  import LetterCheckList from '@/components/letter/LetterCheckList.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useLetterEditor } from '@/composables/useLetterEditor'
  import { maxLength, required } from '@/utils/validation'

  // Saves the letter as a new template, or as a new version of one (GLD-120).
  // The values left as fixed text are listed, and reading them again is
  // confirmed: they would be printed in the letters of every other case.
  // versionNo is the version the letter was opened on: another one saved since
  // is refused, even when the page has read the template again.
  const props = defineProps<{ template?: LetterTemplate, contentBlobId?: string, versionNo: number }>()
  const open = defineModel<boolean>({ required: true })
  const emit = defineEmits<{ saved: [template: LetterTemplate] }>()
  const { t } = useI18n()
  const { report, toMessage } = useApiErrors()
  const editor = useLetterEditor()
  const { checks } = editor

  const caseTypes = ref<CaseType[]>([])
  const name = ref('')
  const description = ref('')
  const caseType = ref<string | null>(null)
  const comment = ref('')
  const confirmed = ref(false)
  const busy = ref(false)
  const failure = ref('')

  const nextVersion = computed(() => props.versionNo + 1)
  const valid = computed(() => {
    if (!confirmed.value || comment.value.length > 1000) return false
    return !!props.template || (!!caseType.value && !!name.value.trim() && name.value.length <= 200 && description.value.length <= 2000)
  })

  watch(open, async isOpen => {
    if (!isOpen) return
    confirmed.value = false
    failure.value = ''
    if (props.template || caseTypes.value.length > 0) return
    try {
      caseTypes.value = await listCaseTypes()
    } catch (error) {
      report(error)
    }
  })

  function send (): Promise<LetterTemplate | undefined> {
    const placements = editor.state.placements
    if (props.template) {
      return addLetterTemplateVersion(props.template.id, {
        expectedVersionNo: props.versionNo, contentBlobId: props.contentBlobId, placements, comment: comment.value.trim(),
      })
    }
    return createLetterTemplate({
      name: name.value.trim(), description: description.value.trim(), caseTypeCode: caseType.value ?? '',
      contentBlobId: props.contentBlobId ?? '', placements, reason: comment.value.trim(),
    })
  }

  async function save () {
    if (!valid.value || busy.value) return
    busy.value = true
    failure.value = ''
    try {
      const saved = await send()
      open.value = false
      comment.value = ''
      if (saved) emit('saved', saved)
    } catch (error) {
      failure.value = toMessage(error)
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <v-dialog v-model="open" max-width="640" :persistent="busy" scrollable>
    <v-card>
      <v-card-title>{{ template ? t('letterTemplates.saveVersion', { n: nextVersion }) : t('letterTemplates.saveNew') }}</v-card-title>

      <v-card-text>
        <template v-if="!template">
          <v-text-field v-model="name" :label="t('letterTemplates.name')" :rules="[required(t), maxLength(t, 200)]" />

          <v-select
            v-model="caseType"
            :hint="t('letterTemplates.caseTypeHint')"
            item-title="label"
            item-value="code"
            :items="caseTypes"
            :label="t('letterTemplates.caseType')"
            persistent-hint
          />

          <v-textarea
            v-model="description"
            auto-grow
            class="mt-2"
            :label="t('letterTemplates.description')"
            rows="2"
            :rules="[maxLength(t, 2000)]"
          />
        </template>

        <v-text-field v-model="comment" :label="template ? t('letterTemplates.comment') : t('letterTemplates.reason')" :rules="[maxLength(t, 1000)]" />

        <v-alert v-if="checks.length > 0" class="mb-2" type="warning" variant="tonal">
          <p class="mb-2">{{ t('letterTemplates.checkIntro') }}</p>
          <LetterCheckList :checks="checks" />
        </v-alert>

        <v-checkbox v-model="confirmed" color="primary" hide-details :label="t('letterTemplates.confirm')" />

        <v-alert
          v-if="failure"
          class="mt-2"
          density="compact"
          type="error"
          variant="tonal"
        >{{ failure }}</v-alert>
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn :disabled="busy" variant="text" @click="open = false">{{ t('letterTemplates.backToLetter') }}</v-btn>

        <v-btn
          color="primary"
          :disabled="!valid"
          :loading="busy"
          variant="flat"
          @click="save"
        >{{ t('actions.common.save') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
