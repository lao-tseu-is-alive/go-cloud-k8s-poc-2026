<script setup lang="ts">
  import type { PortalAccount } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { createPortalAccount, disablePortalAccount, listPortalAccounts } from '@/api/portalClient'
  import UserLabel from '@/components/core/UserLabel.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useUiStore } from '@/stores/ui'
  import { formatDateTime } from '@/utils/formatters'
  import { maxLength, required } from '@/utils/validation'

  // The portal accounts of a person (GLD-086), administered by administrators:
  // one active account maps a citizen's sign-in id to the actor; a disabled
  // one stays as history.
  const props = defineProps<{ actorId: string }>()

  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()

  const accounts = ref<PortalAccount[]>([])
  const externalId = ref('')
  const busy = ref(false)
  const disabling = ref<PortalAccount | null>(null)
  const reason = ref('')
  const active = computed(() => accounts.value.some(a => !a.disabledAt))

  async function load () {
    try {
      accounts.value = await listPortalAccounts(props.actorId)
    } catch (error) {
      report(error)
    }
  }

  async function create () {
    const id = externalId.value.trim()
    if (!id) return
    busy.value = true
    try {
      await createPortalAccount({ actorId: props.actorId, externalId: id })
      ui.notify(t('portalStaff.account.messages.created'), 'success')
      externalId.value = ''
      await load()
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  async function disable () {
    const account = disabling.value
    if (!account || !reason.value.trim()) return
    busy.value = true
    try {
      await disablePortalAccount(account.id, reason.value.trim())
      ui.notify(t('portalStaff.account.messages.disabled'), 'success')
      disabling.value = null
      await load()
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  function askDisable (account: PortalAccount) {
    reason.value = ''
    disabling.value = account
  }

  watch(() => props.actorId, load, { immediate: true })
</script>

<template>
  <v-card class="mb-4">
    <v-card-title class="text-subtitle-1">
      <v-icon class="me-1" icon="mdi-account-key-outline" size="small" />{{ t('portalStaff.account.title') }}
    </v-card-title>

    <v-card-text>
      <p class="text-caption text-medium-emphasis mb-2">{{ t('portalStaff.account.hint') }}</p>

      <p v-if="accounts.length === 0" class="text-medium-emphasis">{{ t('portalStaff.account.empty') }}</p>

      <v-list v-else density="compact">
        <v-list-item v-for="account in accounts" :key="account.id" :class="{ 'text-medium-emphasis': account.disabledAt }">
          <v-list-item-title>{{ account.externalId }}</v-list-item-title>

          <v-list-item-subtitle>
            {{ account.disabledAt
              ? t('portalStaff.account.disabled', { date: formatDateTime(account.disabledAt) })
              : t('portalStaff.account.active', { date: formatDateTime(account.createdAt) }) }}
            · <UserLabel :id="account.createdBy" />
          </v-list-item-subtitle>

          <template v-if="!account.disabledAt" #append>
            <v-btn color="error" size="small" variant="text" @click="askDisable(account)">{{ t('portalStaff.account.disable') }}</v-btn>
          </template>
        </v-list-item>
      </v-list>

      <v-form v-if="!active" class="d-flex align-start ga-2 mt-2" @submit.prevent="create">
        <v-text-field
          v-model="externalId"
          density="compact"
          :hint="t('portalStaff.account.externalIdHint')"
          :label="t('portalStaff.account.externalId')"
          persistent-hint
          :rules="[maxLength(t, 200)]"
        />

        <v-btn
          color="primary"
          :disabled="!externalId.trim()"
          :loading="busy"
          type="submit"
          variant="flat"
        >
          {{ t('portalStaff.account.create') }}
        </v-btn>
      </v-form>
    </v-card-text>

    <v-dialog max-width="480" :model-value="!!disabling" @update:model-value="disabling = null">
      <v-card>
        <v-card-title>{{ t('portalStaff.account.disableTitle') }}</v-card-title>

        <v-card-text>
          <v-text-field v-model="reason" :label="t('portalStaff.account.reason')" :rules="[required(t), maxLength(t, 2000)]" />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="disabling = null">{{ t('actions.common.cancel') }}</v-btn>

          <v-btn
            color="error"
            :disabled="!reason.trim()"
            :loading="busy"
            variant="flat"
            @click="disable"
          >{{ t('actions.common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-card>
</template>
