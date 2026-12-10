<script setup lang="ts">
  import type { NotificationSubscription, NotificationSubscriptionEvent } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { deleteSubscription, setSubscription } from '@/api/notificationClient'
  import CaseTypeSelect from '@/components/case/CaseTypeSelect.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'
  import { CASE_EVENTS, DEFAULT_CASE_EVENTS, DEFAULT_TYPE_EVENTS, eventKey, orderedEvents, TYPE_EVENTS } from '@/utils/subscriptions'

  // Follow a case or a case type for oneself (GLD-111): tick the events, save,
  // or stop following. Opened without caseId nor caseTypeCode, it asks for
  // the type first (« Suivre un type » on the subscriptions page).
  const open = defineModel<boolean>({ default: false })
  const props = defineProps<{
    caseId?: string
    caseTypeCode?: string
    /** The case or the type, as the title shows it. */
    label?: string
    subscription?: NotificationSubscription | null
  }>()
  const emit = defineEmits<{ changed: [subscription: NotificationSubscription | null] }>()
  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()

  const chosen = ref<NotificationSubscriptionEvent[]>([])
  const pickedType = ref<string | undefined>()
  const saving = ref(false)

  const forCase = computed(() => Boolean(props.caseId))
  const events = computed(() => forCase.value ? CASE_EVENTS : TYPE_EVENTS)
  const typeCode = computed(() => props.caseTypeCode ?? pickedType.value)
  const canSave = computed(() => chosen.value.length > 0 && (forCase.value || Boolean(typeCode.value)))

  watch(open, isOpen => {
    if (!isOpen) return
    pickedType.value = undefined
    const defaults = forCase.value ? DEFAULT_CASE_EVENTS : DEFAULT_TYPE_EVENTS
    chosen.value = [...(props.subscription?.events ?? defaults)]
  })

  async function save () {
    saving.value = true
    try {
      const target = forCase.value ? { caseId: props.caseId } : { caseTypeCode: typeCode.value }
      const sub = await setSubscription({ ...target, events: orderedEvents(chosen.value) })
      ui.notify(t('subscriptions.saved'), 'success')
      emit('changed', sub)
      open.value = false
    } catch (error) {
      report(error)
    } finally {
      saving.value = false
    }
  }

  async function unfollow () {
    if (!props.subscription) return
    saving.value = true
    try {
      await deleteSubscription(props.subscription.id)
      ui.notify(t('subscriptions.unfollowed'), 'success')
      emit('changed', null)
      open.value = false
    } catch (error) {
      report(error)
    } finally {
      saving.value = false
    }
  }
</script>

<template>
  <v-dialog v-model="open" max-width="560">
    <v-card :subtitle="label" :title="t(forCase ? 'subscriptions.dialog.caseTitle' : 'subscriptions.dialog.typeTitle')">
      <v-card-text>
        <CaseTypeSelect v-if="!forCase && !caseTypeCode" v-model="pickedType" class="mb-2" />

        <p class="text-body-2 text-medium-emphasis mb-2">{{ t('subscriptions.dialog.intro') }}</p>

        <v-checkbox
          v-for="e in events"
          :key="e"
          v-model="chosen"
          color="primary"
          density="compact"
          :hint="t(`subscriptions.events.${eventKey(e)}.hint`)"
          :label="t(`subscriptions.events.${eventKey(e)}.label`)"
          persistent-hint
          :value="e"
        />

        <v-alert
          v-if="!forCase && chosen.length > 1"
          class="mt-3"
          density="compact"
          type="info"
          variant="tonal"
        >
          {{ t('subscriptions.dialog.typeVolume') }}
        </v-alert>
      </v-card-text>

      <v-card-actions>
        <v-btn
          v-if="subscription"
          color="error"
          :disabled="saving"
          prepend-icon="mdi-eye-off-outline"
          variant="text"
          @click="unfollow"
        >{{ t('subscriptions.unfollow') }}</v-btn>

        <v-spacer />
        <v-btn variant="text" @click="open = false">{{ t('actions.common.cancel') }}</v-btn>

        <v-btn
          color="primary"
          :disabled="!canSave"
          :loading="saving"
          variant="flat"
          @click="save"
        >{{ t('actions.common.save') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
