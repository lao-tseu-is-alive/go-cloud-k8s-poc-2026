<script setup lang="ts">
  import type { Task, TaskStatus } from '@/api/types'
  import type { ListSort } from '@/utils/listSort'
  import { computed, ref, watch } from 'vue'
  import { useI18n } from 'vue-i18n'
  import { getMyAccess } from '@/api/accessClient'
  import { listMyTasks } from '@/api/taskClient'
  import DispositionApprovalsCard from '@/components/retention/DispositionApprovalsCard.vue'
  import TaskDialogs from '@/components/task/TaskDialogs.vue'
  import { TASK_STATUSES } from '@/components/task/taskForm'
  import TaskTable from '@/components/task/TaskTable.vue'
  import { useApiErrors } from '@/composables/useApiErrors'
  import { useI18nEnum } from '@/composables/useI18nEnum'
  import { LEVEL_RANK } from '@/composables/useMyAccess'
  import { toOrderBy } from '@/utils/listSort'

  // The caller's tasks across cases, earliest deadline first: assigned to them
  // and, optionally, to the units they belong to, with the disposal approvals
  // waiting for them; the « Mes tâches » tab of « Mon tableau de bord » (GLD-088).
  const { t } = useI18n()
  const { enumLabel } = useI18nEnum()
  const { report } = useApiErrors()
  const PAGE_SIZE = 50

  const tasks = ref<Task[]>([])
  const sort = ref<ListSort>()
  const total = ref(0)
  const nextToken = ref('')
  const loading = ref(false)
  const includeUnits = ref(true)
  const statuses = ref<TaskStatus[]>([])
  const dialogs = ref<InstanceType<typeof TaskDialogs> | null>(null)

  const overdue = computed(() => tasks.value.filter(task => task.overdue).length)

  // The cases of the listed tasks the caller manages (MANAGE or above), read
  // once per case: only there are reassigning and rewriting offered (GLD-099).
  const managedCases = ref(new Map<string, boolean>())

  async function loadManagedCases () {
    const unknown = [...new Set(tasks.value.map(task => task.caseId))].filter(id => !managedCases.value.has(id))
    const levels = await Promise.all(unknown.map(id => getMyAccess(id).catch(() => undefined)))
    const next = new Map(managedCases.value)
    for (const [i, id] of unknown.entries()) {
      next.set(id, LEVEL_RANK[levels[i]?.level ?? 'PERMISSION_NONE'] >= LEVEL_RANK.PERMISSION_MANAGE)
    }
    managedCases.value = next
  }

  function manages (task: Task): boolean {
    return managedCases.value.get(task.caseId) ?? false
  }

  async function load (append = false) {
    loading.value = true
    try {
      const res = await listMyTasks({
        statuses: statuses.value.length > 0 ? statuses.value : undefined,
        orderBy: toOrderBy(sort.value),
        includeUnits: includeUnits.value || undefined,
        pageSize: PAGE_SIZE,
        pageToken: append ? nextToken.value : undefined,
      })
      tasks.value = append ? [...tasks.value, ...(res.tasks ?? [])] : (res.tasks ?? [])
      total.value = res.totalSize ?? 0
      nextToken.value = res.nextPageToken ?? ''
      await loadManagedCases()
    } catch (error) {
      report(error)
    } finally {
      loading.value = false
    }
  }

  watch([includeUnits, statuses, sort], () => load(), { immediate: true })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center ga-2 mb-4">
      <v-chip size="small">{{ t('tasks.mine.count', { n: total }) }}</v-chip>
      <v-chip v-if="overdue > 0" color="error" prepend-icon="mdi-alarm" size="small">{{ t('tasks.mine.overdue', { n: overdue }) }}</v-chip>
    </div>

    <DispositionApprovalsCard />

    <v-card>
      <v-card-text>
        <div class="d-flex flex-wrap align-center ga-4 mb-2">
          <v-chip-group v-model="statuses" column filter multiple>
            <v-chip
              v-for="status in TASK_STATUSES"
              :key="status"
              size="small"
              :value="status"
              variant="outlined"
            >
              {{ enumLabel('TaskStatus', status) }}
            </v-chip>
          </v-chip-group>

          <v-switch
            v-model="includeUnits"
            color="primary"
            density="compact"
            hide-details
            :label="t('tasks.mine.includeUnits')"
          />
        </div>

        <v-progress-linear v-if="loading" class="mb-2" color="primary" indeterminate />
        <p v-if="!loading && tasks.length === 0" class="text-medium-emphasis">{{ t('tasks.mine.empty') }}</p>

        <TaskTable
          v-else
          v-model:sort="sort"
          can-edit
          :manages="manages"
          show-case
          :tasks="tasks"
          @assign="dialogs?.openAssign($event)"
          @edit="dialogs?.openEdit($event)"
          @history="dialogs?.openHistory($event)"
          @move="(task, move) => dialogs?.openMove(task, move)"
          @respond="dialogs?.openRespond($event)"
        />

        <div v-if="nextToken" class="d-flex justify-center mt-2">
          <v-btn :loading="loading" variant="text" @click="load(true)">{{ t('actions.common.loadMore') }} ({{ tasks.length }} / {{ total }})</v-btn>
        </div>
      </v-card-text>
    </v-card>

    <TaskDialogs ref="dialogs" @changed="load()" />
  </div>
</template>
