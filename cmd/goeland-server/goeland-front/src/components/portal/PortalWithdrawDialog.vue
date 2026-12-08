<script setup lang="ts">
  import type { PortalRequestDetail } from '@/api/types'
  import { computed, ref } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { withdrawMyRequest } from '@/api/citizenPortalClient'
  import { ApiError } from '@/api/client'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'

  // The citizen withdraws a request it filed (GLD-101) while no employee has
  // taken it in charge; the reason goes to the service, the request is closed.
  const props = defineProps<{ caseId: string }>()
  const emit = defineEmits<{ withdrawn: [detail: PortalRequestDetail], close: [] }>()
  const { t } = useI18n()
  const ui = useUiStore()
  const { toMessage } = useApiErrors()

  const MAX_REASON = 2000
  const open = ref(true)
  const reason = ref('')
  const sending = ref(false)
  const error = ref('')

  const canSend = computed(() => reason.value.trim() !== '' && reason.value.length <= MAX_REASON && !sending.value)

  function close () {
    open.value = false
    emit('close')
  }

  async function send () {
    if (!canSend.value) {
      return
    }
    sending.value = true
    error.value = ''
    try {
      const detail = await withdrawMyRequest(props.caseId, { reason: reason.value.trim() })
      ui.notify(t('portal.withdraw.done'), 'success')
      emit('withdrawn', detail)
      open.value = false
    } catch (error_) {
      error.value = error_ instanceof ApiError && error_.code === 'failed_precondition'
        ? t('portal.withdraw.tooLate')
        : `${t('portal.withdraw.failed')} ${toMessage(error_)}`
    } finally {
      sending.value = false
    }
  }
</script>

<template>
  <v-dialog v-model="open" max-width="560" :persistent="sending" @after-leave="emit('close')">
    <v-card>
      <v-card-title class="text-wrap">{{ t('portal.withdraw.title') }}</v-card-title>

      <v-card-text>
        <p class="text-body-2 mb-4">{{ t('portal.withdraw.intro') }}</p>

        <v-textarea
          v-model="reason"
          auto-grow
          autofocus
          :counter="MAX_REASON"
          :disabled="sending"
          :label="t('portal.withdraw.reason')"
          rows="3"
        />

        <v-alert
          v-if="error"
          class="mt-2"
          density="compact"
          type="error"
          variant="tonal"
        >{{ error }}</v-alert>
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn :disabled="sending" variant="text" @click="close">{{ t('portal.answer.cancel') }}</v-btn>

        <v-btn
          color="error"
          :disabled="!canSend"
          :loading="sending"
          prepend-icon="mdi-close-circle-outline"
          variant="flat"
          @click="send"
        >
          {{ t('portal.withdraw.confirm') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
