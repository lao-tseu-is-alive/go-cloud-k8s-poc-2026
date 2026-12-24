<script setup lang="ts">
  import type { LetterTemplate } from '@/api/types'
  import { storeToRefs } from 'pinia'
  import { ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useRouter } from 'vue-router'
  import { listAllLetterTemplates } from '@/api/letterClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useAuthStore } from '@/stores/auth'
  import { formatDate } from '@/utils/formatters'

  // The letter templates (GLD-120), by case type, for the template managers.
  const { t } = useI18n()
  const router = useRouter()
  const { report } = useApiErrors()
  const { isTemplateManager } = storeToRefs(useAuthStore())
  const templates = ref<LetterTemplate[]>([])
  const includeInactive = ref(false)
  const loading = ref(false)

  async function load () {
    if (!isTemplateManager.value) return
    loading.value = true
    try {
      templates.value = await listAllLetterTemplates(includeInactive.value)
    } catch (error) {
      report(error)
    } finally {
      loading.value = false
    }
  }

  const open = (x: LetterTemplate) => void router.push(`/letter-templates/${x.id}`)

  watch([includeInactive, isTemplateManager], load, { immediate: true })
</script>

<template>
  <v-container>
    <v-alert v-if="!isTemplateManager" type="warning" variant="tonal">{{ t('letterTemplates.forbidden') }}</v-alert>

    <template v-else>
      <div class="d-flex flex-wrap align-center ga-2 mb-4">
        <h1 class="text-h4">{{ t('letterTemplates.title') }}</h1>
        <v-spacer />
        <v-btn color="primary" prepend-icon="mdi-plus" to="/letter-templates/new" variant="flat">{{ t('letterTemplates.create') }}</v-btn>
      </div>

      <p class="text-body-2 text-medium-emphasis mb-2">{{ t('letterTemplates.intro') }}</p>
      <v-switch v-model="includeInactive" color="primary" hide-details :label="t('letterTemplates.includeInactive')" />

      <v-card class="mt-2">
        <v-progress-linear v-if="loading" color="primary" indeterminate />
        <p v-if="!loading && templates.length === 0" class="pa-4 text-medium-emphasis">{{ t('letterTemplates.empty') }}</p>

        <v-table v-else>
          <thead>
            <tr>
              <th scope="col">{{ t('letterTemplates.name') }}</th>
              <th scope="col">{{ t('letterTemplates.caseType') }}</th>
              <th scope="col">{{ t('letterTemplates.version') }}</th>
              <th scope="col">{{ t('letterTemplates.savedOn') }}</th>
            </tr>
          </thead>

          <tbody>
            <tr
              v-for="x in templates"
              :key="x.id"
              class="clickable"
              tabindex="0"
              @click="open(x)"
              @keydown.enter="open(x)"
            >
              <td>
                {{ x.name }}
                <v-chip v-if="!x.isActive" class="ml-2" size="x-small" variant="outlined">{{ t('letterTemplates.inactive') }}</v-chip>
                <div class="text-caption text-medium-emphasis">{{ x.description }}</div>
              </td>

              <td>{{ x.caseTypeLabel }}</td>
              <td>{{ x.currentVersion?.versionNo }}</td>
              <td>{{ formatDate(x.currentVersion?.createdAt) }}</td>
            </tr>
          </tbody>
        </v-table>
      </v-card>
    </template>
  </v-container>
</template>

<style scoped>
  .clickable {
    cursor: pointer;
  }
</style>
