<script setup lang="ts">
  import type { AppNotification } from '@/api/types'
  import { storeToRefs } from 'pinia'
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { useRouter } from 'vue-router'
  import { notificationApi } from '@/api/notificationClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useAuthStore } from '@/stores/auth'
  import { formatDateTime } from '@/utils/formatters'
  import { categoryKey, notificationCase, notificationIcon, notificationLink } from '@/utils/notifications'
  import NotificationPreferencesDialog from './NotificationPreferencesDialog.vue'

  // The bell (GLD-102): one's latest notifications and the unread count, for
  // an employee or a citizen (each on its own API). The count is refreshed
  // every minute and when the menu opens; opening a notice marks it read.
  const props = defineProps<{ citizen: boolean }>()
  const { t } = useI18n()
  const router = useRouter()
  const { report } = useApiErrors()
  const api = computed(() => notificationApi(props.citizen))
  // The mail preferences matter only when the server mails the notifications.
  const { notificationEmail } = storeToRefs(useAuthStore())

  const RECENT = 10
  const POLL_MS = 60_000
  const notices = ref<AppNotification[]>([])
  const unread = ref(0)
  const loading = ref(false)
  const prefsOpen = ref(false)
  const menuOpen = ref(false)
  let timer: ReturnType<typeof setInterval> | undefined

  async function load (quiet = false) {
    loading.value = !quiet
    try {
      const page = await api.value.list({ pageSize: RECENT })
      notices.value = page.notifications ?? []
      unread.value = page.unreadCount ?? 0
    } catch (error) {
      if (!quiet) report(error)
    } finally {
      loading.value = false
    }
  }

  async function open (n: AppNotification) {
    menuOpen.value = false
    try {
      if (!n.readAt) {
        unread.value = await api.value.markRead({ ids: [n.id] })
        n.readAt = new Date().toISOString()
      }
    } catch (error) {
      report(error)
    }
    const to = notificationLink(n, props.citizen)
    if (to) await router.push(to)
  }

  async function markAll () {
    try {
      unread.value = await api.value.markRead({ all: true })
      await load(true)
    } catch (error) {
      report(error)
    }
  }

  onMounted(() => {
    void load(true)
    timer = setInterval(() => void load(true), POLL_MS)
  })
  onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <v-menu v-model="menuOpen" :close-on-content-click="false" location="bottom end" @update:model-value="o => o && load()">
    <template #activator="{ props: activator }">
      <v-btn
        v-bind="activator"
        :aria-label="t('notifications.bell', { n: unread })"
        icon
        :title="t('notifications.bell', { n: unread })"
        variant="text"
      >
        <v-badge v-if="unread > 0" color="error" :content="unread > 99 ? '99+' : unread">
          <v-icon icon="mdi-bell-outline" />
        </v-badge>

        <v-icon v-else icon="mdi-bell-outline" />
      </v-btn>
    </template>

    <v-card max-width="420" min-width="320">
      <v-card-title class="d-flex align-center text-subtitle-1">
        {{ t('notifications.title') }}
        <v-spacer />
        <v-btn :disabled="unread === 0" size="small" variant="text" @click="markAll">{{ t('notifications.markAll') }}</v-btn>
      </v-card-title>

      <v-progress-linear v-if="loading" color="primary" indeterminate />

      <v-list v-if="notices.length > 0" density="compact" lines="three">
        <v-list-item
          v-for="n in notices"
          :key="n.id"
          :active="!n.readAt"
          color="primary"
          :prepend-icon="notificationIcon(n.category)"
          @click="open(n)"
        >
          <v-list-item-title :class="{ 'font-weight-bold': !n.readAt }">
            {{ t(`notifications.categories.${categoryKey(n.category)}.notice`) }}
          </v-list-item-title>

          <v-list-item-subtitle>{{ notificationCase(n) }}</v-list-item-subtitle>
          <v-list-item-subtitle class="text-caption">{{ formatDateTime(n.createdAt) }}</v-list-item-subtitle>
        </v-list-item>
      </v-list>

      <v-card-text v-else-if="!loading" class="text-medium-emphasis">{{ t('notifications.none') }}</v-card-text>

      <v-divider v-if="notificationEmail || !citizen" />

      <v-card-actions v-if="notificationEmail || !citizen" class="flex-wrap">
        <v-btn
          v-if="!citizen"
          prepend-icon="mdi-eye-outline"
          size="small"
          to="/subscriptions"
          variant="text"
          @click="menuOpen = false"
        >
          {{ t('subscriptions.title') }}
        </v-btn>

        <v-btn
          v-if="notificationEmail"
          prepend-icon="mdi-email-edit-outline"
          size="small"
          variant="text"
          @click="menuOpen = false; prefsOpen = true"
        >
          {{ t('notifications.preferences.open') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-menu>

  <NotificationPreferencesDialog v-if="notificationEmail" v-model="prefsOpen" :citizen="citizen" />
</template>
