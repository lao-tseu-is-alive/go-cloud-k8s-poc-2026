<script setup lang="ts">
  import type { DocumentVersion, SubjectRelationship } from '@/api/types'
  import type { RequesterShares } from '@/composables/useRequesterShares'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listRelationshipsPage } from '@/api/coreClient'
  import { listDocumentVersions } from '@/api/documentClient'
  import UserLabel from '@/components/core/UserLabel.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useDebouncedSearch } from '@/composables/useDebouncedSearch'
  import { useUiStore } from '@/stores/ui'
  import { formatDateTime } from '@/utils/formatters'

  // What the requester of a case sees on the portal (GLD-086): the entries and
  // document versions shared with them, their own answers included, and the
  // sharing of one version of a document of the case. Shown only when a
  // requester of the case has a portal account.
  const props = defineProps<{ caseId: string, requester: RequesterShares, canShare?: boolean }>()

  const { t } = useI18n()
  const { report } = useApiErrors()
  const ui = useUiStore()

  const shares = computed(() => props.requester.shares.value.toReversed())

  const dialogOpen = ref(false)
  const documentId = ref<string | null>(null)
  const versions = ref<DocumentVersion[]>([])
  const versionId = ref<string | null>(null)
  const busy = ref(false)

  // The case's documents, searched on the server (a case may hold many).
  const { results: documents, loading: searching, run, schedule } = useDebouncedSearch<SubjectRelationship[]>(
    async query => (await listRelationshipsPage(props.caseId, {
      outgoing: true, relationshipTypeCode: 'CASE_HAS_DOCUMENT', pageSize: 50, otherQuery: query || undefined,
    })).relationships ?? [],
    [],
  )
  const documentItems = computed(() => documents.value
    .filter(r => r.target?.id)
    .map(r => ({ value: r.target?.id as string, title: r.target?.displayLabel || r.target?.id || '' })))
  const versionItems = computed(() => versions.value.map(v => ({
    value: v.id,
    title: t('timeline.pinnedVersion', { n: v.versionNo ?? 0 }),
    subtitle: [formatDateTime(v.createdAt), props.requester.index.value.versions.has(v.id) ? t('portalStaff.shared') : ''].filter(Boolean).join(' · '),
    props: { disabled: props.requester.index.value.versions.has(v.id) },
  })))

  function openDialog () {
    documentId.value = null
    versionId.value = null
    versions.value = []
    dialogOpen.value = true
    void run('')
  }

  // The latest version not yet shared is proposed.
  watch(documentId, async id => {
    versions.value = []
    versionId.value = null
    if (!id) return
    try {
      versions.value = (await listDocumentVersions(id)).toSorted((a, b) => (b.versionNo ?? 0) - (a.versionNo ?? 0))
      versionId.value = versions.value.find(v => !props.requester.index.value.versions.has(v.id))?.id ?? null
    } catch (error) {
      report(error)
    }
  })

  async function shareVersion () {
    if (!versionId.value) return
    busy.value = true
    try {
      await props.requester.share([{ documentVersionId: versionId.value }])
      ui.notify(t('portalStaff.messages.shared', { n: 1 }), 'success')
      dialogOpen.value = false
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }

  function byRequester (sharedBy?: string): boolean {
    return !!sharedBy?.startsWith('portal:')
  }
</script>

<template>
  <v-card class="mb-4">
    <v-card-title class="d-flex align-center text-subtitle-1">
      <v-icon class="me-1" icon="mdi-account-arrow-right-outline" size="small" />{{ t('portalStaff.title') }}
      <v-spacer />

      <v-btn
        v-if="canShare"
        color="orange-darken-2"
        prepend-icon="mdi-file-send-outline"
        size="small"
        variant="tonal"
        @click="openDialog"
      >
        {{ t('portalStaff.actions.shareDocument') }}
      </v-btn>
    </v-card-title>

    <v-card-text>
      <p class="text-caption text-medium-emphasis mb-2">{{ t('portalStaff.hint') }}</p>

      <p v-if="shares.length === 0" class="text-medium-emphasis">{{ t('portalStaff.empty') }}</p>

      <v-list v-else density="compact">
        <v-list-item
          v-for="share in shares"
          :key="share.id"
          :href="share.entryId ? `#entry-${share.entryId}` : undefined"
          :prepend-icon="share.entryId ? 'mdi-timeline-text-outline' : 'mdi-file-document-outline'"
          :to="share.documentId && share.label ? `/documents/${encodeURIComponent(share.documentId)}` : undefined"
        >
          <v-list-item-title>
            {{ share.label || (share.entryId ? t('portalStaff.untitledEntry') : t('timeline.restrictedDocument')) }}
            <span v-if="share.versionNo" class="text-medium-emphasis"> · {{ t('timeline.pinnedVersion', { n: share.versionNo }) }}</span>
          </v-list-item-title>

          <v-list-item-subtitle>
            {{ formatDateTime(share.sharedAt) }} ·
            <span v-if="byRequester(share.sharedBy)">{{ t('portalStaff.fromRequester') }}</span>
            <UserLabel v-else :id="share.sharedBy" />
          </v-list-item-subtitle>
        </v-list-item>
      </v-list>
    </v-card-text>

    <v-dialog v-model="dialogOpen" max-width="560">
      <v-card>
        <v-card-title>{{ t('portalStaff.actions.shareDocument') }}</v-card-title>

        <v-card-text>
          <v-autocomplete
            v-model="documentId"
            :items="documentItems"
            :label="t('portalStaff.fields.document')"
            :loading="searching"
            no-filter
            @update:search="schedule($event ?? '')"
          />

          <v-select
            v-model="versionId"
            :disabled="!documentId"
            :items="versionItems"
            :label="t('portalStaff.fields.version')"
          />

          <v-alert density="compact" type="warning" variant="tonal">{{ t('portalStaff.confirmDocument') }}</v-alert>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="dialogOpen = false">{{ t('actions.common.cancel') }}</v-btn>

          <v-btn
            color="orange-darken-2"
            :disabled="!versionId"
            :loading="busy"
            variant="flat"
            @click="shareVersion"
          >
            {{ t('portalStaff.actions.confirmShare') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-card>
</template>
