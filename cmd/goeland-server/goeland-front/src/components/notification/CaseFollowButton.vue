<script setup lang="ts">
  import type { NotificationSubscription } from '@/api/types'
  import { onMounted, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listSubscriptions } from '@/api/notificationClient'
  import { useApiErrors } from '@/composables/useApiErrors'
  import SubscriptionDialog from './SubscriptionDialog.vue'

  // « Suivre ce dossier » on the case page (GLD-111): shows whether one
  // follows the case and opens its events; for oneself only.
  const props = defineProps<{ caseId: string, label?: string }>()
  const { t } = useI18n()
  const { report } = useApiErrors()

  const subscription = ref<NotificationSubscription | null>(null)
  const dialog = ref(false)

  async function load () {
    try {
      const res = await listSubscriptions(props.caseId)
      subscription.value = res.subscriptions?.[0] ?? null
    } catch (error) {
      report(error)
    }
  }

  onMounted(load)
  watch(() => props.caseId, load)
</script>

<template>
  <v-btn
    :color="subscription ? 'primary' : undefined"
    :prepend-icon="subscription ? 'mdi-eye-check-outline' : 'mdi-eye-plus-outline'"
    :title="t(subscription ? 'subscriptions.followingHint' : 'subscriptions.followHint')"
    :variant="subscription ? 'tonal' : 'outlined'"
    @click="dialog = true"
  >{{ t(subscription ? 'subscriptions.following' : 'subscriptions.follow') }}</v-btn>

  <SubscriptionDialog
    v-model="dialog"
    :case-id="caseId"
    :label="label"
    :subscription="subscription"
    @changed="s => subscription = s"
  />
</template>
