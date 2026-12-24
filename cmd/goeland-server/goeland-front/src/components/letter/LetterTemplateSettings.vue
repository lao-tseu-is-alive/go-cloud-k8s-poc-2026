<script setup lang="ts">
  import type { LetterTemplate, LetterTemplateVersion } from '@/api/types'
  import type { LetterTemplateSettings } from '@/utils/letters'
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { downloadLetterVersion, updateLetterTemplate } from '@/api/letterClient'
  import UserLabel from '@/components/core/UserLabel.vue'
  import LetterUploadField from '@/components/letter/LetterUploadField.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'
  import { formatDateTime } from '@/utils/formatters'
  import { maxLength, required } from '@/utils/validation'

  // How a template is offered and its versions (GLD-120): the name, the
  // description, whether employees may use it, the letters to edit in Word, and
  // the edited letter to upload again, which keeps its fields. The page holds
  // what is typed, so it survives a change of tab or a new letter.
  const props = defineProps<{ template: LetterTemplate, versions: LetterTemplateVersion[] }>()
  const settings = defineModel<LetterTemplateSettings>('settings', { required: true })
  const emit = defineEmits<{ updated: [], uploaded: [contentBlobId: string] }>()
  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()
  const busy = ref(false)

  const valid = computed(() => !!settings.value.name.trim() && settings.value.name.length <= 200 && settings.value.description.length <= 2000)

  async function save () {
    if (!valid.value) return
    busy.value = true
    try {
      await updateLetterTemplate(props.template.id, {
        name: settings.value.name.trim(), description: settings.value.description.trim(), isActive: settings.value.isActive,
      })
      ui.notify(t('letterTemplates.updated'), 'success')
      emit('updated')
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  async function download (v: LetterTemplateVersion, original = false) {
    const suffix = original ? t('letterTemplates.original') : `v${v.versionNo}`
    try {
      await downloadLetterVersion(props.template.id, v.versionNo ?? 0, `${props.template.name} - ${suffix}.docx`, original)
    } catch (error) {
      report(error)
    }
  }
</script>

<template>
  <v-card class="mb-4" :title="t('letterTemplates.settings')">
    <v-card-text>
      <v-text-field v-model="settings.name" :label="t('letterTemplates.name')" :rules="[required(t), maxLength(t, 200)]" />

      <v-textarea
        v-model="settings.description"
        auto-grow
        :label="t('letterTemplates.description')"
        rows="2"
        :rules="[maxLength(t, 2000)]"
      />

      <v-switch v-model="settings.isActive" color="primary" hide-details :label="t('letterTemplates.isActive')" />

      <v-btn
        class="mt-3"
        color="primary"
        :disabled="!valid"
        :loading="busy"
        variant="flat"
        @click="save"
      >{{ t('actions.common.save') }}</v-btn>
    </v-card-text>
  </v-card>

  <v-card :title="t('letterTemplates.versions')">
    <v-card-text>
      <p class="text-body-2 mb-3">{{ t('letterTemplates.editInWord') }}</p>
      <LetterUploadField :label="t('letterTemplates.uploadEdited')" @uploaded="emit('uploaded', $event)" />

      <v-table>
        <thead>
          <tr>
            <th scope="col">{{ t('letterTemplates.version') }}</th>
            <th scope="col">{{ t('letterTemplates.savedOn') }}</th>
            <th scope="col">{{ t('letterTemplates.comment') }}</th>
            <th scope="col">{{ t('letterTemplates.letter') }}</th>
          </tr>
        </thead>

        <tbody>
          <tr v-for="v in versions" :key="v.id">
            <td>{{ v.versionNo }}</td>
            <td>{{ formatDateTime(v.createdAt) }} · <UserLabel :id="v.createdBy" /></td>
            <td>{{ v.comment || '—' }}</td>

            <td>
              <v-btn prepend-icon="mdi-download" size="small" variant="text" @click="download(v)">{{ t('letterTemplates.withFields') }}</v-btn>
              <v-btn size="small" variant="text" @click="download(v, true)">{{ t('letterTemplates.original') }}</v-btn>
            </td>
          </tr>
        </tbody>
      </v-table>
    </v-card-text>
  </v-card>
</template>
