<script setup lang="ts">
  import type { NotificationDelivery } from '@/api/types'
  import { onMounted, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listFailedNotifications } from '@/api/notificationClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { formatDateTime } from '@/utils/formatters'
  import { categoryKey, notificationCase, notificationLink } from '@/utils/notifications'

  // The notification e-mails given up after their last attempt (GLD-102),
  // newest first: who they were for, the address and the relay's last error.
  const { t } = useI18n()
  const { report } = useApiErrors()

  const deliveries = ref<NotificationDelivery[]>([])
  const nextPageToken = ref('')
  const loading = ref(false)

  async function load (more = false) {
    loading.value = true
    try {
      const page = await listFailedNotifications(more ? nextPageToken.value : undefined)
      deliveries.value = more ? [...deliveries.value, ...(page.deliveries ?? [])] : (page.deliveries ?? [])
      nextPageToken.value = page.nextPageToken ?? ''
    } catch (error) {
      report(error)
    } finally {
      loading.value = false
    }
  }

  /** The staff page of the case; a citizen's notice opens the same case. */
  function caseLink (d: NotificationDelivery): string | undefined {
    return d.notification ? notificationLink(d.notification, false) : undefined
  }

  onMounted(() => load())
</script>

<template>
  <div>
    <div class="d-flex align-center mb-4">
      <p class="text-body-2 text-medium-emphasis">{{ t('notifications.failed.intro') }}</p>
      <v-spacer />
      <v-btn :loading="loading" prepend-icon="mdi-refresh" variant="text" @click="load()">{{ t('actions.common.refresh') }}</v-btn>
    </div>

    <p v-if="deliveries.length === 0 && !loading" class="text-body-2 text-medium-emphasis">{{ t('notifications.failed.none') }}</p>

    <v-table v-else density="compact">
      <thead>
        <tr>
          <th scope="col">{{ t('notifications.failed.at') }}</th>
          <th scope="col">{{ t('notifications.failed.recipient') }}</th>
          <th scope="col">{{ t('notifications.failed.to') }}</th>
          <th scope="col">{{ t('notifications.failed.case') }}</th>
          <th scope="col">{{ t('notifications.failed.attempts') }}</th>
          <th scope="col">{{ t('notifications.failed.error') }}</th>
        </tr>
      </thead>

      <tbody>
        <tr v-for="d in deliveries" :key="d.notification?.id">
          <td class="text-caption text-no-wrap">{{ formatDateTime(d.notification?.createdAt) }}</td>

          <td>
            {{ d.recipientId }}
            <div class="text-caption text-medium-emphasis">{{ t(`notifications.categories.${categoryKey(d.notification?.category)}.label`) }}</div>
          </td>

          <td class="failed-panel__wrap">{{ d.emailTo }}</td>

          <td>
            <router-link v-if="caseLink(d)" :to="caseLink(d)!">{{ d.notification ? notificationCase(d.notification) : '' }}</router-link>
          </td>

          <td>{{ d.attempts }}</td>
          <td class="text-caption failed-panel__wrap">{{ d.lastError }}</td>
        </tr>
      </tbody>
    </v-table>

    <div v-if="nextPageToken" class="text-center mt-2">
      <v-btn :loading="loading" variant="text" @click="load(true)">{{ t('notifications.failed.more') }}</v-btn>
    </div>
  </div>
</template>

<style scoped>
  .failed-panel__wrap {
    max-width: 360px;
    overflow-wrap: anywhere;
  }
</style>
