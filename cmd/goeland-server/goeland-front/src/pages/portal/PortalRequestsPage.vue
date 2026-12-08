<script setup lang="ts">
  import type { PortalRequest } from '@/api/types'
  import { onMounted, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listMyRequests } from '@/api/citizenPortalClient'
  import PortalStatusChip from '@/components/portal/PortalStatusChip.vue'
  import { formatDate } from '@/utils/formatters'

  // « Mes demandes » (GLD-086): the citizen's requests, those awaiting its
  // answer first; each opens what the services shared with it.
  const { t } = useI18n()
  const requests = ref<PortalRequest[]>([])
  const loading = ref(true)
  const failed = ref(false)

  function reference (r: PortalRequest): string {
    return [r.businessRefNamespace, r.businessRef].filter(Boolean).join(' ')
  }

  onMounted(async () => {
    try {
      const list = await listMyRequests()
      requests.value = list.toSorted((a, b) => (b.awaitingAnswer ?? 0) - (a.awaitingAnswer ?? 0))
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  })
</script>

<template>
  <v-container class="portal-page">
    <div class="d-flex flex-wrap align-center ga-2 mb-1">
      <h1 class="text-h5 flex-grow-1">{{ t('portal.myRequests') }}</h1>
      <v-btn color="primary" prepend-icon="mdi-plus" to="/portail/nouvelle-demande" variant="flat">{{ t('portal.file.title') }}</v-btn>
    </div>

    <p class="text-body-2 text-medium-emphasis mb-4">{{ t('portal.intro') }}</p>

    <v-progress-linear v-if="loading" color="primary" indeterminate />

    <v-alert v-else-if="failed" type="error" variant="tonal">{{ t('portal.loadFailed') }}</v-alert>

    <v-alert v-else-if="requests.length === 0" type="info" variant="tonal">{{ t('portal.empty') }}</v-alert>

    <v-card
      v-for="r in requests"
      :key="r.caseId"
      class="mb-3"
      :to="`/portail/demandes/${encodeURIComponent(r.caseId)}`"
      variant="outlined"
    >
      <v-card-item>
        <template #prepend>
          <v-icon :color="r.awaitingAnswer ? 'warning' : undefined" icon="mdi-folder-account-outline" />
        </template>

        <v-card-title class="text-wrap">{{ r.title }}</v-card-title>

        <v-card-subtitle class="text-wrap">
          {{ reference(r) }}<template v-if="r.caseTypeLabel"> · {{ r.caseTypeLabel }}</template>
        </v-card-subtitle>

        <template #append>
          <PortalStatusChip :status="r.status" />
        </template>
      </v-card-item>

      <v-card-text class="request-facts text-body-2">
        <span>{{ t('portal.openedOn', { date: formatDate(r.openedAt) }) }}</span>
        <span v-if="r.closedAt">{{ t('portal.closedOn', { date: formatDate(r.closedAt) }) }}</span>
        <span v-if="r.serviceLabel">{{ t('portal.service', { service: r.serviceLabel }) }}</span>
        <span v-if="r.lastSharedAt">{{ t('portal.lastShared', { date: formatDate(r.lastSharedAt) }) }}</span>

        <v-chip
          v-if="r.awaitingAnswer"
          color="warning"
          label
          prepend-icon="mdi-message-reply-text-outline"
          size="small"
        >
          {{ t('portal.awaiting', r.awaitingAnswer) }}
        </v-chip>
      </v-card-text>
    </v-card>
  </v-container>
</template>

<style scoped>
  .portal-page {
    max-width: 960px;
  }

  .request-facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 16px;
  }
</style>
