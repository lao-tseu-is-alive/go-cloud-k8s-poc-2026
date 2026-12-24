<script setup lang="ts">
  import type { LetterTemplate, LetterTemplateVersion } from '@/api/types'
  import { storeToRefs } from 'pinia'
  import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
  import { getLetterTemplate, type LetterSource, listLetterFields, outlineLetter } from '@/api/letterClient'
  import LetterEditorTabs from '@/components/letter/LetterEditorTabs.vue'
  import LetterUploadField from '@/components/letter/LetterUploadField.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { createLetterEditor, type LetterEditor } from '@/composables/useLetterEditor'
  import { useAuthStore } from '@/stores/auth'
  import { useUiStore } from '@/stores/ui'
  import { readOutline, readPlacements } from '@/utils/letterOutline'

  // Prepares a letter template without a developer (GLD-120): upload a Word
  // letter, replace what changes from one case to the next by fields, save. An
  // existing template opens on its last version.
  const { t } = useI18n()
  const route = useRoute()
  const router = useRouter()
  const { toMessage } = useApiErrors()
  const ui = useUiStore()
  const { isTemplateManager } = storeToRefs(useAuthStore())

  const template = ref<LetterTemplate>()
  const versions = ref<LetterTemplateVersion[]>([])
  const opened = shallowRef<{ key: number, source: LetterSource, editor: LetterEditor }>()
  const loading = ref(false)
  const failure = ref('')
  const id = computed(() => (typeof route.params.id === 'string' ? route.params.id : ''))
  const dirty = computed(() => !!opened.value?.editor.state.dirty)
  let letters = 0

  /** Opens a letter in a new editor; an uploaded one is not saved yet. */
  async function open (source: LetterSource) {
    loading.value = true
    failure.value = ''
    try {
      const [outline, fields] = await Promise.all([outlineLetter(source), listLetterFields()])
      const placements = readPlacements(outline.placements)
      const editor = createLetterEditor(t, readOutline(outline), fields, placements)
      if ('contentBlobId' in source) {
        editor.state.dirty = true
        const found = placements.length > 0 ? 'letterTemplates.found' : 'letterTemplates.foundNone'
        if (template.value || placements.length > 0) editor.say({ key: found, params: { n: placements.length } }, placements.length === 0)
      }
      opened.value = { key: ++letters, source, editor }
    } catch (error) {
      failure.value = toMessage(error)
    } finally {
      loading.value = false
    }
  }

  async function readTemplate () {
    const res = await getLetterTemplate(id.value)
    template.value = res.template
    versions.value = res.versions ?? []
  }

  async function load () {
    if (!isTemplateManager.value) return
    template.value = undefined
    versions.value = []
    opened.value = undefined
    failure.value = ''
    if (!id.value) return
    try {
      await readTemplate()
      await open({ templateId: id.value })
    } catch (error) {
      failure.value = toMessage(error)
    }
  }

  async function saved (x: LetterTemplate) {
    if (opened.value) opened.value.editor.state.dirty = false
    ui.notify(t('letterTemplates.saved', { name: x.name, n: x.currentVersion?.versionNo ?? 1 }), 'success')
    await (id.value ? load() : router.replace(`/letter-templates/${x.id}`))
  }

  async function refresh () {
    try {
      await readTemplate()
    } catch (error) {
      failure.value = toMessage(error)
    }
  }

  function leaving (e: BeforeUnloadEvent) {
    if (dirty.value) e.preventDefault()
  }

  watch([id, isTemplateManager], load, { immediate: true })
  onMounted(() => window.addEventListener('beforeunload', leaving))
  onBeforeUnmount(() => window.removeEventListener('beforeunload', leaving))
  onBeforeRouteLeave(() => !dirty.value || window.confirm(t('letterTemplates.leave')))
</script>

<template>
  <v-container fluid>
    <v-alert v-if="!isTemplateManager" type="warning" variant="tonal">{{ t('letterTemplates.forbidden') }}</v-alert>

    <template v-else>
      <div class="d-flex flex-wrap align-center ga-2 mb-2">
        <v-btn :aria-label="t('letterTemplates.title')" icon="mdi-arrow-left" to="/letter-templates" variant="text" />
        <h1 class="text-h5">{{ template?.name ?? t('letterTemplates.create') }}</h1>
        <v-chip v-if="template" size="small">{{ template.caseTypeLabel }}</v-chip>
        <v-chip v-if="template" size="small" variant="outlined">{{ t('letterTemplates.versionNo', { n: template.currentVersion?.versionNo ?? 1 }) }}</v-chip>
        <v-chip v-if="template && !template.isActive" size="small" variant="outlined">{{ t('letterTemplates.inactive') }}</v-chip>
      </div>

      <v-progress-linear v-if="loading" color="primary" indeterminate />
      <v-alert v-if="failure" class="mb-4" type="error" variant="tonal">{{ failure }}</v-alert>

      <v-card v-if="!id && !opened" class="mx-auto" max-width="720" :title="t('letterTemplates.uploadTitle')">
        <v-card-text>
          <p class="mb-4">{{ t('letterTemplates.uploadIntro') }}</p>
          <LetterUploadField :label="t('letterTemplates.upload')" @uploaded="open({ contentBlobId: $event })" />
        </v-card-text>
      </v-card>

      <LetterEditorTabs
        v-if="opened"
        :key="opened.key"
        :editor="opened.editor"
        :source="opened.source"
        :template="template"
        :versions="versions"
        @saved="saved"
        @updated="refresh"
        @uploaded="open({ contentBlobId: $event })"
      />
    </template>
  </v-container>
</template>
