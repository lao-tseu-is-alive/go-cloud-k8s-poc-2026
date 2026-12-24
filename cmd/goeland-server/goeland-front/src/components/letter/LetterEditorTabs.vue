<script setup lang="ts">
  import type { LetterSource } from '@/api/letterClient'
  import type { LetterTemplate, LetterTemplateVersion } from '@/api/types'
  import type { LetterEditor } from '@/composables/useLetterEditor'
  import type { LetterTemplateSettings as Settings } from '@/utils/letters'
  import { provide, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import LetterPreviewPanel from '@/components/letter/LetterPreviewPanel.vue'
  import LetterSaveDialog from '@/components/letter/LetterSaveDialog.vue'
  import LetterTemplateSettings from '@/components/letter/LetterTemplateSettings.vue'
  import LetterWorkspace from '@/components/letter/LetterWorkspace.vue'
  import { letterEditorKey } from '@/composables/useLetterEditor'

  // One letter being prepared (GLD-120): place the fields, look at the preview,
  // save; an existing template adds its settings and versions.
  const props = defineProps<{
    editor: LetterEditor
    source: LetterSource
    /** The last version when the letter was opened, 0 for a new template. */
    versionNo: number
    template?: LetterTemplate
    versions: LetterTemplateVersion[]
  }>()
  const settings = defineModel<Settings>('settings', { required: true })
  const emit = defineEmits<{ saved: [template: LetterTemplate], updated: [], uploaded: [contentBlobId: string] }>()
  // The page gives each letter its own instance (:key), so the editor never changes here.

  const { state } = props.editor
  provide(letterEditorKey, props.editor)
  const { t } = useI18n()
  const tab = ref('place')
  const saving = ref(false)
</script>

<template>
  <div class="d-flex flex-wrap align-center ga-2 mb-4">
    <v-tabs v-model="tab" color="primary">
      <v-tab value="place">{{ t('letterTemplates.tabs.place') }}</v-tab>
      <v-tab value="preview">{{ t('letterTemplates.tabs.preview') }}</v-tab>
      <v-tab v-if="template" value="settings">{{ t('letterTemplates.tabs.settings') }}</v-tab>
    </v-tabs>

    <v-spacer />
    <span v-if="state.dirty" class="text-body-2 text-medium-emphasis">{{ t('letterTemplates.unsaved') }}</span>

    <v-btn
      color="primary"
      :disabled="state.placements.length === 0 || (!!template && !state.dirty)"
      prepend-icon="mdi-check"
      variant="flat"
      @click="saving = true"
    >{{ t('letterTemplates.save') }}</v-btn>
  </div>

  <LetterWorkspace v-if="tab === 'place'" />
  <LetterPreviewPanel v-else-if="tab === 'preview'" :source="source" />

  <LetterTemplateSettings
    v-else-if="template"
    v-model:settings="settings"
    :template="template"
    :versions="versions"
    @updated="emit('updated')"
    @uploaded="emit('uploaded', $event)"
  />

  <LetterSaveDialog
    v-model="saving"
    :content-blob-id="'contentBlobId' in source ? source.contentBlobId : undefined"
    :template="template"
    :version-no="versionNo"
    @saved="emit('saved', $event)"
  />
</template>
