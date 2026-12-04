<script setup lang="ts">
  import type { ShareWithRequesterRequest, TimelineEntry } from '@/api/types'
  import type { RequesterShares } from '@/composables/useRequesterShares'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { unsharedCitedVersions } from '@/components/portal/requesterShares'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useI18nEnum } from '@/composables/useI18nEnum'
  import { useUiStore } from '@/stores/ui'

  // Confirms sharing a timeline entry with the requester (GLD-086): a sending,
  // never withdrawn. The versions the entry cites and pins are offered with it,
  // checked, so the citizen gets the letter with its attachments.
  const props = defineProps<{ requester: RequesterShares }>()
  const entry = defineModel<TimelineEntry | null>('entry', { default: null })

  const { t } = useI18n()
  const { enumLabel } = useI18nEnum()
  const { report } = useApiErrors()
  const ui = useUiStore()

  const cited = computed(() => (entry.value ? unsharedCitedVersions(entry.value, props.requester.index.value) : []))
  const versions = ref<string[]>([])
  const busy = ref(false)

  watch(entry, e => {
    versions.value = e ? cited.value.map(d => d.documentVersionId as string) : []
  })

  async function confirm () {
    const e = entry.value
    if (!e) return
    busy.value = true
    try {
      const targets: ShareWithRequesterRequest[] = [{ entryId: e.id }, ...versions.value.map(documentVersionId => ({ documentVersionId }))]
      await props.requester.share(targets)
      ui.notify(t('portalStaff.messages.shared', { n: targets.length }), 'success')
      entry.value = null
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <v-dialog max-width="560" :model-value="!!entry" @update:model-value="entry = null">
    <v-card v-if="entry">
      <v-card-title>{{ t('portalStaff.actions.share') }}</v-card-title>

      <v-card-text>
        <p class="mb-2">
          <strong>{{ enumLabel('TimelineEntryType', entry.entryType) }}</strong>
          <span v-if="entry.title"> — {{ entry.title }}</span>
        </p>

        <v-alert class="mb-3" density="compact" type="warning" variant="tonal">{{ t('portalStaff.confirmEntry') }}</v-alert>

        <template v-if="cited.length > 0">
          <div class="text-subtitle-2 mb-1">{{ t('portalStaff.citedDocuments') }}</div>

          <v-checkbox
            v-for="doc in cited"
            :key="doc.id"
            v-model="versions"
            density="compact"
            hide-details
            :label="`${doc.documentLabel} · ${t('timeline.pinnedVersion', { n: doc.documentVersionNo })}`"
            :value="doc.documentVersionId"
          />
        </template>
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn variant="text" @click="entry = null">{{ t('actions.common.cancel') }}</v-btn>

        <v-btn color="orange-darken-2" :loading="busy" variant="flat" @click="confirm">
          {{ t('portalStaff.actions.confirmShare') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
