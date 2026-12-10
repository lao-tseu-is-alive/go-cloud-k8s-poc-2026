<script setup lang="ts">
  import type { NotificationPreference } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { notificationApi } from '@/api/notificationClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'
  import { categoryKey } from '@/utils/notifications'

  // Whether each kind of notification is also mailed (GLD-102); the server
  // says which kinds the person has (an employee's three, a citizen's two).
  // Notifications are listed in the application in any case.
  const open = defineModel<boolean>({ default: false })
  const props = defineProps<{ citizen: boolean }>()
  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()
  const api = computed(() => notificationApi(props.citizen))

  const prefs = ref<NotificationPreference[]>([])
  const loading = ref(false)
  const saving = ref(false)

  watch(open, async isOpen => {
    if (!isOpen) return
    loading.value = true
    try {
      prefs.value = await api.value.preferences()
    } catch (error) {
      report(error)
    } finally {
      loading.value = false
    }
  })

  async function save () {
    saving.value = true
    try {
      prefs.value = await api.value.updatePreferences(prefs.value.map(p => ({ category: p.category, email: p.email ?? false })))
      ui.notify(t('notifications.preferences.saved'), 'success')
      open.value = false
    } catch (error) {
      report(error)
    } finally {
      saving.value = false
    }
  }
</script>

<template>
  <v-dialog v-model="open" max-width="520">
    <v-card :loading="loading" :title="t('notifications.preferences.title')">
      <v-card-text>
        <p class="text-body-2 text-medium-emphasis mb-3">{{ t('notifications.preferences.intro') }}</p>

        <v-switch
          v-for="p in prefs"
          :key="p.category"
          v-model="p.email"
          color="primary"
          density="compact"
          :hint="t(`notifications.categories.${categoryKey(p.category)}.hint`)"
          :label="t(`notifications.categories.${categoryKey(p.category)}.label`)"
          persistent-hint
        />
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn variant="text" @click="open = false">{{ t('actions.common.cancel') }}</v-btn>

        <v-btn
          color="primary"
          :disabled="loading || prefs.length === 0"
          :loading="saving"
          variant="flat"
          @click="save"
        >{{ t('actions.common.save') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
