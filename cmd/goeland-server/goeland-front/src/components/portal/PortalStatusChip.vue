<script setup lang="ts">
  import type { CaseStatus } from '@/api/types'
  import { computed } from 'vue'
  import { useI18n } from 'vue-i18n'

  // The status of a citizen's request, in the citizen's words (GLD-086).
  const props = defineProps<{ status?: CaseStatus }>()
  const { t, te } = useI18n()

  const COLORS: Partial<Record<CaseStatus, string>> = {
    CASE_STATUS_OPEN: 'info',
    CASE_STATUS_IN_PROGRESS: 'primary',
    CASE_STATUS_SUSPENDED: 'warning',
    CASE_STATUS_CLOSED: 'success',
  }

  const label = computed(() => {
    const key = `portal.status.${props.status}`
    return props.status && te(key) ? t(key) : ''
  })
</script>

<template>
  <v-chip v-if="label" :color="status ? COLORS[status] : undefined" label size="small">{{ label }}</v-chip>
</template>
