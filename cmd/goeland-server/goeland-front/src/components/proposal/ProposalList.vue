<script setup lang="ts">
  import type { Proposal, RelationshipType } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { listRelationshipTypes } from '@/api/coreClient'
  import { listCaseProposals, listMyProposals, rejectProposal } from '@/api/proposalClient'
  import UserLabel from '@/components/core/UserLabel.vue'
  import ProposalAcceptDialog from '@/components/proposal/ProposalAcceptDialog.vue'
  import { agentLabel, canDecide, isPendingProposal, KIND_ICONS, STATUS_COLORS } from '@/components/proposal/proposalForm'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useI18nEnum } from '@/composables/useI18nEnum'
  import { useAuthStore } from '@/stores/auth'
  import { useUiStore } from '@/stores/ui'
  import { formatDate, formatDateTime } from '@/utils/formatters'
  import { subjectRoute } from '@/utils/subjects'
  import { required } from '@/utils/validation'

  // The proposals of the assistant (GLD-030). With caseId: the case's, pending
  // ones first and the decided ones on demand; without: the pending ones made
  // for the caller across cases (« Mon tableau de bord »). A person accepts
  // (possibly after editing) or rejects with a reason; nothing happens before.
  const props = defineProps<{ caseId?: string, manages?: boolean, reloadKey?: number }>()
  const emit = defineEmits<{ changed: [], count: [pending: number, total: number] }>()

  const { t } = useI18n()
  const { enumLabel } = useI18nEnum()
  const { report } = useApiErrors()
  const auth = useAuthStore()
  const ui = useUiStore()

  const proposals = ref<Proposal[]>([])
  const loading = ref(false)
  const showDecided = ref(false)
  const accepting = ref<Proposal | null>(null)
  const rejecting = ref<Proposal | null>(null)
  const rejectReason = ref('')
  const rejectBusy = ref(false)
  const linkTypes = ref(new Map<string, RelationshipType>())

  const shown = computed(() => showDecided.value ? proposals.value : proposals.value.filter(p => isPendingProposal(p)))

  async function load () {
    loading.value = true
    try {
      proposals.value = props.caseId ? await listCaseProposals(props.caseId) : await listMyProposals()
      emit('count', proposals.value.filter(p => isPendingProposal(p)).length, proposals.value.length)
      await loadLinkTypes()
    } catch (error) {
      report(error)
    } finally {
      loading.value = false
    }
  }

  async function loadLinkTypes () {
    if (linkTypes.value.size > 0 || !proposals.value.some(p => p.proposed?.relationship)) return
    const types = await listRelationshipTypes().catch(() => [])
    linkTypes.value = new Map(types.map(rt => [rt.code, rt]))
  }

  /** The one-line summary of a proposal's content. */
  function summary (p: Proposal): string {
    const c = p.applied ?? p.proposed ?? {}
    if (c.task) return c.task.title ?? ''
    if (c.relationship) return linkLabel(p)
    if (c.circulationAnswer) return enumLabel('CirculationResponse', c.circulationAnswer.response)
    return c.timelineEntry?.title || enumLabel('TimelineEntryType', c.timelineEntry?.entryType)
  }

  /** "Role: other subject" for a link. */
  function linkLabel (p: Proposal): string {
    const code = p.proposed?.relationship?.relationshipTypeCode ?? ''
    const type = linkTypes.value.get(code)
    const role = type?.roleLabel || type?.label || code
    return `${role} : ${p.otherSubject?.displayLabel || t('proposals.hiddenSubject')}`
  }

  function decidable (p: Proposal): boolean {
    return canDecide(p, auth.me?.id, !!props.manages)
  }

  async function onAccepted () {
    accepting.value = null
    ui.notify(t('proposals.messages.accepted'), 'success')
    await load()
    emit('changed')
  }

  function askReject (p: Proposal) {
    rejecting.value = p
    rejectReason.value = ''
  }

  async function doReject () {
    const p = rejecting.value
    if (!p || !rejectReason.value.trim()) return
    rejectBusy.value = true
    try {
      await rejectProposal(p.id, rejectReason.value.trim())
      ui.notify(t('proposals.messages.rejected'), 'success')
      rejecting.value = null
      await load()
    } catch (error) {
      report(error)
    } finally {
      rejectBusy.value = false
    }
  }

  watch([() => props.caseId, () => props.reloadKey], load, { immediate: true })
</script>

<template>
  <div>
    <div v-if="caseId" class="d-flex align-center mb-2">
      <v-switch
        v-model="showDecided"
        color="primary"
        density="compact"
        hide-details
        :label="t('proposals.showDecided')"
      />
    </div>

    <v-progress-linear v-if="loading" indeterminate />

    <p v-if="!loading && shown.length === 0" class="text-body-2 text-medium-emphasis">
      {{ t(caseId ? 'proposals.empty' : 'proposals.emptyMine') }}
    </p>

    <v-card v-for="p in shown" :key="p.id" class="mb-3" variant="outlined">
      <v-card-item>
        <template #prepend><v-icon :icon="KIND_ICONS[p.kind ?? ''] ?? 'mdi-robot-outline'" /></template>
        <v-card-title class="text-body-1 proposal-text">{{ summary(p) }}</v-card-title>

        <v-card-subtitle>
          {{ enumLabel('ProposalKind', p.kind) }} · {{ t('proposals.by', { agent: agentLabel(p) }) }} · {{ formatDateTime(p.createdAt) }}
        </v-card-subtitle>

        <template #append>
          <v-chip :color="STATUS_COLORS[p.status ?? '']" label size="small">{{ enumLabel('ProposalStatus', p.status) }}</v-chip>
        </template>
      </v-card-item>

      <v-card-text>
        <p v-if="!caseId && p.caseId" class="mb-1">
          <router-link :to="`/cases/${p.caseId}`">{{ p.caseLabel || p.caseId }}</router-link>
        </p>

        <p v-if="p.stepLabel" class="text-body-2 mb-1">{{ t('proposals.fields.step') }} : {{ p.stepLabel }}</p>
        <p v-if="p.proposed?.task?.dueAt" class="text-body-2 mb-1">{{ t('tasks.fields.dueAt') }} : {{ formatDate(p.proposed.task.dueAt) }}</p>

        <p v-if="p.proposed?.task?.assigneeUserId" class="text-body-2 mb-1">
          {{ t('proposals.fields.assignee') }} : <UserLabel :id="p.proposed.task.assigneeUserId" />
        </p>

        <p v-if="p.proposed?.circulationAnswer?.text" class="proposal-text mb-1">{{ p.proposed.circulationAnswer.text }}</p>

        <router-link v-if="p.otherSubject && subjectRoute(p.otherSubject)" class="text-body-2" :to="subjectRoute(p.otherSubject)!">
          {{ t('proposals.openSubject') }}
        </router-link>

        <p v-if="p.rationale" class="proposal-text text-medium-emphasis mt-2">
          <strong>{{ t('proposals.fields.rationale') }}</strong> : {{ p.rationale }}
        </p>

        <p v-if="p.decidedAt" class="text-body-2 mt-2">
          {{ t('proposals.decided', { date: formatDateTime(p.decidedAt) }) }}
          <UserLabel v-if="p.decidedBy" :id="p.decidedBy" />
          <span v-if="p.decisionReason"> — {{ p.decisionReason }}</span>
        </p>

        <p v-if="p.kind === 'PROPOSAL_KIND_TIMELINE_ENTRY' && isPendingProposal(p)" class="text-body-2 text-medium-emphasis mt-2">
          {{ t('proposals.timelineHint') }}
        </p>
      </v-card-text>

      <v-card-actions v-if="decidable(p)">
        <v-spacer />
        <v-btn color="error" prepend-icon="mdi-close" variant="text" @click="askReject(p)">{{ t('proposals.actions.reject') }}</v-btn>
        <v-btn color="primary" prepend-icon="mdi-check-circle-outline" variant="flat" @click="accepting = p">{{ t('proposals.actions.review') }}</v-btn>
      </v-card-actions>
    </v-card>

    <ProposalAcceptDialog
      :link-label="accepting ? linkLabel(accepting) : ''"
      :proposal="accepting"
      @accepted="onAccepted"
      @close="accepting = null"
    />

    <v-dialog max-width="480" :model-value="!!rejecting" @update:model-value="rejecting = null">
      <v-card>
        <v-card-title>{{ t('proposals.actions.reject') }}</v-card-title>

        <v-card-text>
          <v-text-field v-model="rejectReason" :label="t('proposals.fields.rejectReason')" :rules="[required(t)]" />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="rejecting = null">{{ t('actions.common.cancel') }}</v-btn>
          <v-btn color="error" :loading="rejectBusy" variant="flat" @click="doReject">{{ t('actions.common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
  .proposal-text {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
