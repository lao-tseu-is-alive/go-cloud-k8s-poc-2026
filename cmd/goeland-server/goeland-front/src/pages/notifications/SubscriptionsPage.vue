<script setup lang="ts">
  import type { NotificationDigest, NotificationSubscription } from '@/api/types'
  import { storeToRefs } from 'pinia'
  import { computed, onMounted, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listSubscriptions, updateDigest } from '@/api/notificationClient'
  import SubscriptionDialog from '@/components/notification/SubscriptionDialog.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useAuthStore } from '@/stores/auth'
  import { useUiStore } from '@/stores/ui'
  import { formatDateTime } from '@/utils/formatters'
  import { eventKey, PERIOD_CHOICES, periodParts, sendsAtHour, subscriptionLink } from '@/utils/subscriptions'

  // « Mes abonnements » (GLD-111): the types and cases one follows, their
  // events, and when their mails come (one digest per period).
  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()
  const { notificationEmail } = storeToRefs(useAuthStore())

  const subscriptions = ref<NotificationSubscription[]>([])
  const digest = ref<NotificationDigest>({ periodHours: 24, sendHour: 7 })
  const loading = ref(false)
  const savingDigest = ref(false)
  const dialog = ref(false)
  const editing = ref<NotificationSubscription | null>(null)

  const types = computed(() => subscriptions.value.filter(s => !s.caseId))
  const cases = computed(() => subscriptions.value.filter(s => s.caseId))
  const periods = computed(() => PERIOD_CHOICES.map(h => ({ value: h, title: periodLabel(h) })))
  const hours = computed(() => Array.from({ length: 24 }, (_, h) => ({ value: h, title: `${String(h).padStart(2, '0')}:00` })))
  const hourLabel = computed(() => t(sendsAtHour(digest.value.periodHours ?? 24) ? 'subscriptions.digest.sendHour' : 'subscriptions.digest.fromHour'))

  /** A period in words: « 4 heures », « 2 jours », « 1 semaine ». */
  function periodLabel (hoursCount: number): string {
    const { unit, n } = periodParts(hoursCount)
    return t(`subscriptions.digest.${unit}`, { n }, n)
  }

  /** What the title of a subscription says. */
  function titleOf (s: NotificationSubscription): string {
    if (!s.caseId) return s.caseTypeLabel || s.caseTypeCode || ''
    const ref = [s.caseBusinessRefNamespace, s.caseBusinessRef].filter(Boolean).join(' ')
    return [ref, s.caseTitle].filter(Boolean).join(' — ')
  }

  async function load () {
    loading.value = true
    try {
      const res = await listSubscriptions()
      subscriptions.value = res.subscriptions ?? []
      if (res.digest) digest.value = res.digest
    } catch (error) {
      report(error)
    } finally {
      loading.value = false
    }
  }

  async function saveDigest () {
    savingDigest.value = true
    try {
      digest.value = await updateDigest(digest.value)
      ui.notify(t('subscriptions.digest.saved'), 'success')
    } catch (error) {
      report(error)
    } finally {
      savingDigest.value = false
    }
  }

  function edit (s: NotificationSubscription | null) {
    editing.value = s
    dialog.value = true
  }

  onMounted(load)
</script>

<template>
  <v-container class="subscriptions-page" fluid>
    <h1 class="text-h5 mb-1">{{ t('subscriptions.title') }}</h1>
    <p class="text-body-2 text-medium-emphasis mb-4">{{ t('subscriptions.intro') }}</p>

    <v-progress-linear v-if="loading" class="mb-2" color="primary" indeterminate />

    <v-card class="mb-4" tag="section">
      <v-card-title class="text-subtitle-1">{{ t('subscriptions.digest.title') }}</v-card-title>

      <v-card-text>
        <v-alert
          v-if="!notificationEmail"
          class="mb-3"
          density="compact"
          type="info"
          variant="tonal"
        >
          {{ t('subscriptions.digest.noMail') }}
        </v-alert>

        <p class="text-body-2 text-medium-emphasis mb-3">{{ t('subscriptions.digest.intro') }}</p>

        <div class="d-flex flex-wrap align-center ga-3">
          <v-select
            v-model="digest.periodHours"
            density="compact"
            hide-details
            :items="periods"
            :label="t('subscriptions.digest.period')"
            max-width="220"
          />

          <v-select
            v-model="digest.sendHour"
            density="compact"
            hide-details
            :items="hours"
            :label="hourLabel"
            max-width="160"
          />

          <v-btn color="primary" :loading="savingDigest" variant="flat" @click="saveDigest">{{ t('actions.common.save') }}</v-btn>
        </div>

        <p v-if="digest.nextDigestAt" class="text-caption text-medium-emphasis mt-3 mb-0">
          {{ t('subscriptions.digest.next', { at: formatDateTime(digest.nextDigestAt) }) }}
        </p>
      </v-card-text>
    </v-card>

    <v-card class="mb-4" tag="section">
      <v-card-title class="d-flex align-center text-subtitle-1">
        {{ t('subscriptions.types.title') }}
        <v-chip class="ml-2" size="small">{{ types.length }}</v-chip>
        <v-spacer />
        <v-btn prepend-icon="mdi-plus" size="small" variant="tonal" @click="edit(null)">{{ t('subscriptions.types.add') }}</v-btn>
      </v-card-title>

      <v-list v-if="types.length > 0" density="compact" lines="two">
        <v-list-item v-for="s in types" :key="s.id" prepend-icon="mdi-shape-outline" :title="titleOf(s)">
          <v-list-item-subtitle>
            {{ (s.events ?? []).map(e => t(`subscriptions.events.${eventKey(e)}.label`)).join(' · ') }}
          </v-list-item-subtitle>

          <template #append>
            <v-btn
              :aria-label="t('subscriptions.edit')"
              icon="mdi-pencil-outline"
              size="small"
              :title="t('subscriptions.edit')"
              variant="text"
              @click="edit(s)"
            />
          </template>
        </v-list-item>
      </v-list>

      <v-card-text v-else class="text-medium-emphasis">{{ t('subscriptions.types.none') }}</v-card-text>
    </v-card>

    <v-card tag="section">
      <v-card-title class="d-flex align-center text-subtitle-1">
        {{ t('subscriptions.cases.title') }}
        <v-chip class="ml-2" size="small">{{ cases.length }}</v-chip>
      </v-card-title>

      <v-list v-if="cases.length > 0" density="compact" lines="two">
        <v-list-item v-for="s in cases" :key="s.id" prepend-icon="mdi-briefcase-outline">
          <v-list-item-title>
            <router-link :to="subscriptionLink(s) ?? '/cases'">{{ titleOf(s) }}</router-link>
          </v-list-item-title>

          <v-list-item-subtitle>
            {{ (s.events ?? []).map(e => t(`subscriptions.events.${eventKey(e)}.label`)).join(' · ') }}
          </v-list-item-subtitle>

          <template #append>
            <v-btn
              :aria-label="t('subscriptions.edit')"
              icon="mdi-pencil-outline"
              size="small"
              :title="t('subscriptions.edit')"
              variant="text"
              @click="edit(s)"
            />
          </template>
        </v-list-item>
      </v-list>

      <v-card-text v-else class="text-medium-emphasis">{{ t('subscriptions.cases.none') }}</v-card-text>
    </v-card>

    <SubscriptionDialog
      v-model="dialog"
      :case-id="editing?.caseId || undefined"
      :case-type-code="editing?.caseTypeCode || undefined"
      :label="editing ? titleOf(editing) : undefined"
      :subscription="editing"
      @changed="load"
    />
  </v-container>
</template>
