<script setup lang="ts">
  import type { PortalDocument, PortalEntry, PortalRequestDetail } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useRoute } from 'vue-router'
  import { downloadPortalDocument, getMyRequest } from '@/api/citizenPortalClient'
  import { ApiError } from '@/api/client'
  import PortalAnswerDialog from '@/components/portal/PortalAnswerDialog.vue'
  import PortalDocumentList from '@/components/portal/PortalDocumentList.vue'
  import PortalStatusChip from '@/components/portal/PortalStatusChip.vue'
  import PortalWithdrawDialog from '@/components/portal/PortalWithdrawDialog.vue'
  import { useUiStore } from '@/stores/ui'
  import { formatDate, formatDateTime } from '@/utils/formatters'
  import { portalStepKeys } from '@/utils/portalRoutes'

  // One of the citizen's requests (GLD-086): its steps, what the services
  // shared with it, most recent first, and the requests for more information
  // it may answer. Nothing else of the case reaches this page.
  const { t, te } = useI18n()
  const route = useRoute()
  const ui = useUiStore()
  const detail = ref<PortalRequestDetail | null>(null)
  const loading = ref(true)
  const notFound = ref(false)
  const failed = ref(false)
  const answering = ref<PortalEntry | null>(null)
  const withdrawing = ref(false)

  const caseId = computed(() => String(route.params.caseId ?? ''))
  const request = computed(() => detail.value?.request)
  const reference = computed(() => [request.value?.businessRefNamespace, request.value?.businessRef].filter(Boolean).join(' '))
  const steps = computed(() => {
    const list = detail.value?.steps ?? []
    const keys = portalStepKeys(list.map(s => s.status))
    return list.map((s, i) => ({ key: keys[i], at: s.at }))
  })
  // Most recent first; the server lists them oldest first, so reversing before
  // the (stable) sort keeps an acknowledgement above the filing it answers.
  const entries = computed(() => (detail.value?.entries ?? [])
    .toReversed()
    .toSorted((a, b) => (b.occurredAt ?? '').localeCompare(a.occurredAt ?? '')))
  const documents = computed(() => detail.value?.documents ?? [])
  const byVersion = computed(() => new Map(documents.value.map(d => [d.versionId, d])))

  function entryLabel (e: PortalEntry): string {
    if (e.filing) {
      return t('portal.news.filing')
    }
    if (e.fromRequester) {
      return t('portal.news.from')
    }
    if (e.acknowledgement) {
      return t('portal.ack.label')
    }
    const key = `portal.entryType.${e.entryType}`
    return te(key) ? t(key) : ''
  }

  // The acknowledgement is written in the employees' language: the portal
  // rewrites it in the citizen's from the reference and the filing time.
  function entryTitle (e: PortalEntry): string | undefined {
    return e.acknowledgement ? t('portal.ack.title') : e.title
  }

  function entryBody (e: PortalEntry): string | undefined {
    if (!e.acknowledgement) {
      return e.body
    }
    return t('portal.ack.body', { reference: reference.value, date: formatDateTime(e.occurredAt) })
  }

  function cited (e: PortalEntry): PortalDocument[] {
    return (e.documentVersionIds ?? []).flatMap(id => byVersion.value.get(id) ?? [])
  }

  async function download (doc: PortalDocument) {
    try {
      await downloadPortalDocument(doc)
    } catch {
      ui.notify(t('portal.documents.downloadFailed'), 'error')
    }
  }

  async function load () {
    loading.value = true
    notFound.value = false
    failed.value = false
    try {
      detail.value = await getMyRequest(caseId.value)
    } catch (error_) {
      detail.value = null
      if (error_ instanceof ApiError && (error_.status === 404 || error_.status === 400)) {
        notFound.value = true
      } else {
        failed.value = true
      }
    } finally {
      loading.value = false
    }
  }

  function onAnswered (updated: PortalRequestDetail) {
    detail.value = updated
    answering.value = null
  }

  function onWithdrawn (updated: PortalRequestDetail) {
    detail.value = updated
    withdrawing.value = false
  }

  watch(caseId, load, { immediate: true })
</script>

<template>
  <v-container class="portal-page">
    <v-btn class="mb-2 px-0" prepend-icon="mdi-arrow-left" to="/portail" variant="text">{{ t('portal.back') }}</v-btn>

    <v-progress-linear v-if="loading" color="primary" indeterminate />

    <v-alert v-else-if="notFound" type="info" variant="tonal">{{ t('portal.notFound') }}</v-alert>

    <v-alert v-else-if="failed" type="error" variant="tonal">{{ t('portal.loadFailed') }}</v-alert>

    <template v-else-if="request">
      <div class="d-flex flex-wrap align-center ga-2 mb-1">
        <h1 class="text-h5">{{ request.title }}</h1>
        <PortalStatusChip :status="request.status" />
      </div>

      <p class="text-body-2 text-medium-emphasis mb-4">
        {{ reference }}<template v-if="request.caseTypeLabel"> · {{ request.caseTypeLabel }}</template>
        <template v-if="request.serviceLabel"> · {{ t('portal.service', { service: request.serviceLabel }) }}</template>
      </p>

      <v-alert
        v-if="request.withdrawable"
        class="mb-4"
        density="compact"
        icon="mdi-information-outline"
        type="info"
        variant="tonal"
      >
        <div class="d-flex flex-wrap align-center ga-2">
          <span class="flex-grow-1">{{ t('portal.withdraw.hint') }}</span>

          <v-btn
            color="error"
            prepend-icon="mdi-close-circle-outline"
            size="small"
            variant="outlined"
            @click="withdrawing = true"
          >
            {{ t('portal.withdraw.action') }}
          </v-btn>
        </div>
      </v-alert>

      <v-row>
        <v-col cols="12" md="8">
          <h2 class="text-subtitle-1 font-weight-medium mb-2">{{ t('portal.news.title') }}</h2>

          <v-alert v-if="entries.length === 0" type="info" variant="tonal">{{ t('portal.news.empty') }}</v-alert>

          <v-card
            v-for="e in entries"
            :key="e.id"
            class="mb-3"
            :color="e.answerable && !e.answered ? 'warning' : undefined"
            :variant="e.answerable && !e.answered ? 'tonal' : 'outlined'"
          >
            <v-card-item>
              <v-card-subtitle class="d-flex flex-wrap align-center ga-2">
                <v-chip
                  :color="e.fromRequester ? 'secondary' : undefined"
                  label
                  :prepend-icon="e.fromRequester ? 'mdi-home-account' : undefined"
                  size="x-small"
                >
                  {{ entryLabel(e) }}
                </v-chip>

                <span>{{ formatDateTime(e.occurredAt) }}</span>
              </v-card-subtitle>

              <v-card-title class="text-wrap">{{ entryTitle(e) }}</v-card-title>
            </v-card-item>

            <v-card-text>
              <p v-if="entryBody(e)" class="entry-body">{{ entryBody(e) }}</p>

              <div v-if="cited(e).length > 0" class="mt-3">
                <div class="text-caption text-medium-emphasis mb-1">{{ t('portal.news.documents') }}</div>
                <PortalDocumentList :documents="cited(e)" @download="download" />
              </div>
            </v-card-text>

            <v-card-actions v-if="e.answerable || e.answered">
              <v-chip
                v-if="e.answered"
                color="success"
                label
                prepend-icon="mdi-check"
                size="small"
              >
                {{ t('portal.news.answered') }}
              </v-chip>

              <v-spacer />

              <v-btn
                v-if="e.answerable"
                color="primary"
                prepend-icon="mdi-message-reply-text-outline"
                :variant="e.answered ? 'text' : 'flat'"
                @click="answering = e"
              >
                {{ t('portal.news.answer') }}
              </v-btn>
            </v-card-actions>
          </v-card>
        </v-col>

        <v-col cols="12" md="4">
          <v-card class="mb-4" variant="outlined">
            <v-card-title class="text-subtitle-1">{{ t('portal.steps.title') }}</v-card-title>

            <v-card-text>
              <v-timeline align="start" density="compact" side="end" truncate-line="both">
                <v-timeline-item
                  v-for="(s, i) in steps"
                  :key="i"
                  :dot-color="i === steps.length - 1 ? 'primary' : 'grey'"
                  size="x-small"
                >
                  <div class="font-weight-medium">{{ t(`portal.steps.${s.key}`) }}</div>
                  <div class="text-caption text-medium-emphasis">{{ formatDate(s.at) }}</div>
                </v-timeline-item>
              </v-timeline>
            </v-card-text>
          </v-card>

          <v-card variant="outlined">
            <v-card-title class="text-subtitle-1">{{ t('portal.documents.title') }}</v-card-title>

            <v-card-text>
              <p v-if="documents.length === 0" class="text-body-2 text-medium-emphasis">{{ t('portal.documents.empty') }}</p>
              <PortalDocumentList v-else :documents="documents" @download="download" />
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>
    </template>

    <PortalAnswerDialog
      v-if="answering"
      :case-id="caseId"
      :entry="answering"
      @answered="onAnswered"
      @close="answering = null"
    />

    <PortalWithdrawDialog
      v-if="withdrawing"
      :case-id="caseId"
      @close="withdrawing = false"
      @withdrawn="onWithdrawn"
    />
  </v-container>
</template>

<style scoped>
  .portal-page {
    max-width: 1100px;
  }

  .entry-body {
    white-space: pre-line;
  }
</style>
