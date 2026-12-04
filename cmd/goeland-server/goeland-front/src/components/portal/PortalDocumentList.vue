<script setup lang="ts">
  import type { PortalDocument } from '@/api/types'
  import { useI18n } from 'vue-i18n'
  import { formatBytes, formatDate } from '@/utils/formatters'

  // Documents shared with the citizen, each saved with one click (GLD-086).
  defineProps<{ documents: PortalDocument[] }>()
  const emit = defineEmits<{ download: [doc: PortalDocument] }>()
  const { t } = useI18n()
</script>

<template>
  <v-list class="py-0" density="compact">
    <v-list-item
      v-for="d in documents"
      :key="d.versionId"
      :aria-label="t('portal.documents.download', { title: d.title })"
      class="px-1"
      prepend-icon="mdi-file-download-outline"
      rounded
      @click="emit('download', d)"
    >
      <v-list-item-title class="text-wrap">{{ d.title }}</v-list-item-title>

      <v-list-item-subtitle>
        {{ formatDate(d.sharedAt) }} · {{ formatBytes(d.sizeBytes) }}
        <template v-if="(d.versionNo ?? 0) > 1"> · {{ t('portal.documents.version', { n: d.versionNo }) }}</template>
        <template v-if="d.fromRequester"> · {{ t('portal.documents.yours') }}</template>
      </v-list-item-subtitle>
    </v-list-item>
  </v-list>
</template>
