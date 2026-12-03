<script setup lang="ts">
  import type { CirculationResponse, Proposal, ProposalContent, TaskType } from '@/api/types'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { acceptProposal } from '@/api/proposalClient'
  import { listTaskTypes } from '@/api/taskClient'
  import UserLabel from '@/components/core/UserLabel.vue'
  import { appliedContent, copyContent, editableContent } from '@/components/proposal/proposalForm'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useI18nEnum } from '@/composables/useI18nEnum'
  import { fromLocalInput, toLocalInput } from '@/utils/dateInput'
  import { maxLength, required } from '@/utils/validation'

  // Accepting a proposal (GLD-030): its content is shown pre-filled and may be
  // edited first; the server runs the action as the caller with the usual
  // rules and records what was applied next to what was proposed.
  const props = defineProps<{ proposal: Proposal | null, linkLabel?: string }>()
  const emit = defineEmits<{ close: [], accepted: [] }>()

  const { t } = useI18n()
  const { enumLabel } = useI18nEnum()
  const { report } = useApiErrors()

  const RESPONSES: CirculationResponse[] = [
    'CIRCULATION_RESPONSE_FAVORABLE', 'CIRCULATION_RESPONSE_UNFAVORABLE', 'CIRCULATION_RESPONSE_COMMENT',
    'CIRCULATION_RESPONSE_NOT_CONCERNED', 'CIRCULATION_RESPONSE_NEED_MORE_INFO',
  ]
  const responseItems = computed(() => RESPONSES.map(value => ({ value, title: enumLabel('CirculationResponse', value) })))

  const content = ref<ProposalContent>({})
  const dueInput = ref('')
  const note = ref('')
  const busy = ref(false)
  const taskTypes = ref<TaskType[]>([])

  watch(() => props.proposal, async p => {
    if (!p) return
    content.value = editableContent(p)
    const due = p.proposed?.task?.dueAt
    dueInput.value = due ? toLocalInput(due) : ''
    note.value = ''
    if (content.value.task && taskTypes.value.length === 0) {
      taskTypes.value = await listTaskTypes().catch(() => [])
    }
  }, { immediate: true })

  /** The edited content, the deadline kept as proposed unless it was changed. */
  function edited (): ProposalContent {
    const out = copyContent(content.value)
    const task = out.task
    if (task) {
      const proposedDue = props.proposal?.proposed?.task?.dueAt
      task.dueAt = proposedDue && dueInput.value === toLocalInput(proposedDue) ? proposedDue : fromLocalInput(dueInput.value)
    }
    return out
  }

  async function accept () {
    const p = props.proposal
    if (!p) return
    busy.value = true
    try {
      await acceptProposal(p.id, { applied: appliedContent(p, edited()), note: note.value.trim() || undefined })
      emit('accepted')
    } catch (error) {
      report(error)
    } finally {
      busy.value = false
    }
  }
</script>

<template>
  <v-dialog max-width="640" :model-value="!!proposal" @update:model-value="emit('close')">
    <v-card v-if="proposal">
      <v-card-title>{{ t('proposals.accept.title') }}</v-card-title>

      <v-card-text>
        <p class="text-body-2 text-medium-emphasis mb-3">{{ t('proposals.accept.hint') }}</p>

        <template v-if="content.task">
          <v-select
            v-model="content.task.taskTypeCode"
            item-title="label"
            item-value="code"
            :items="taskTypes"
            :label="t('tasks.fields.type')"
          />

          <v-text-field v-model="content.task.title" :label="t('tasks.fields.title')" :rules="[required(t), maxLength(t, 500)]" />

          <v-textarea
            v-model="content.task.description"
            auto-grow
            :label="t('tasks.fields.description')"
            rows="2"
            :rules="[maxLength(t, 4000)]"
          />

          <v-text-field v-model="dueInput" clearable :label="t('tasks.fields.dueAt')" type="datetime-local" />

          <p v-if="content.task.assigneeUserId" class="text-body-2">
            {{ t('proposals.fields.assignee') }} : <UserLabel :id="content.task.assigneeUserId" />
          </p>
        </template>

        <p v-else-if="content.relationship" class="text-body-1">{{ linkLabel }}</p>

        <template v-else-if="content.circulationAnswer">
          <p v-if="proposal.stepLabel" class="text-body-2 mb-2">{{ proposal.stepLabel }}</p>
          <v-select v-model="content.circulationAnswer.response" :items="responseItems" :label="t('proposals.fields.response')" />

          <v-textarea
            v-model="content.circulationAnswer.text"
            auto-grow
            :label="t('proposals.fields.answerText')"
            rows="3"
            :rules="[maxLength(t, 4000)]"
          />
        </template>

        <v-text-field v-model="note" class="mt-2" :label="t('proposals.fields.note')" :rules="[maxLength(t, 2000)]" />
      </v-card-text>

      <v-card-actions>
        <v-spacer />
        <v-btn variant="text" @click="emit('close')">{{ t('actions.common.cancel') }}</v-btn>
        <v-btn color="primary" :loading="busy" variant="flat" @click="accept">{{ t('proposals.actions.accept') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>
