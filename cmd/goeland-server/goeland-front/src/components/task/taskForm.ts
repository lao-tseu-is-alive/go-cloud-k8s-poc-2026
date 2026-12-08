import type { TaskMove } from '@/api/taskClient'
import type { Task, TaskStatus } from '@/api/types'

/** Statuses a task can be filtered on, in lifecycle order. */
export const TASK_STATUSES: TaskStatus[] = ['TASK_STATUS_OPEN', 'TASK_STATUS_IN_PROGRESS', 'TASK_STATUS_DONE', 'TASK_STATUS_CANCELLED']

/** The pending statuses (a case cannot close while tasks are in them). */
export const PENDING_STATUSES: TaskStatus[] = ['TASK_STATUS_OPEN', 'TASK_STATUS_IN_PROGRESS']

export function isPending (task: Task): boolean {
  return !!task.status && PENDING_STATUSES.includes(task.status)
}

/** A task created by a circulation: only started here, answered through the circulation. */
export function isCirculationTask (task: Task): boolean {
  return task.origin === 'TASK_ORIGIN_CIRCULATION'
}

/** The origins of tasks people handle directly (GLD-030 AI proposals, GLD-101 portal triage). */
const PEOPLE_OWNED: ReadonlySet<string> = new Set(['TASK_ORIGIN_MANUAL', 'TASK_ORIGIN_AI', 'TASK_ORIGIN_PORTAL'])

/**
 * A task another component manages (circulation, workflow). A task from an
 * accepted AI proposal (GLD-030) or the triage task of a portal filing
 * (GLD-101) belongs to people, like a manual one.
 */
export function isManaged (task: Task): boolean {
  return !!task.origin && !PEOPLE_OWNED.has(task.origin)
}

/**
 * Whether the caller may rewrite a task's content (GLD-099): a pending manual
 * task, by its creator or a manager of the case; being its assignee is not
 * enough. Only hides the button: the server checks again.
 */
export function canRewrite (task: Task, userId: string | undefined, manages: boolean): boolean {
  return isPending(task) && !isManaged(task) && (manages || (!!userId && task.createdBy === userId))
}

/**
 * The moves offered for a task, mirroring the server state machine
 * (task.moves, task.MoveTx); the server stays the authority.
 */
export function allowedMoves (task: Task): TaskMove[] {
  if (isManaged(task)) {
    return task.status === 'TASK_STATUS_OPEN' ? ['start'] : []
  }
  switch (task.status) {
    case 'TASK_STATUS_OPEN': { return ['start', 'complete', 'cancel']
    }
    case 'TASK_STATUS_IN_PROGRESS': { return ['complete', 'cancel']
    }
    case 'TASK_STATUS_DONE':
    case 'TASK_STATUS_CANCELLED': { return ['reopen']
    }
    default: { return []
    }
  }
}

/** Cancelling and reopening need a reason; completing takes an optional note. */
export function moveNeedsText (move: TaskMove): boolean {
  return move === 'cancel' || move === 'reopen'
}

export const MOVE_ICONS: Record<TaskMove, string> = {
  start: 'mdi-play-outline',
  complete: 'mdi-check-circle-outline',
  cancel: 'mdi-close-circle-outline',
  reopen: 'mdi-restore',
}

/** Chip color of a task status. */
export function taskStatusColor (status?: TaskStatus): string {
  switch (status) {
    case 'TASK_STATUS_OPEN': { return 'info'
    }
    case 'TASK_STATUS_IN_PROGRESS': { return 'primary'
    }
    case 'TASK_STATUS_DONE': { return 'success'
    }
    default: { return 'grey'
    }
  }
}

/** Who a task is (to be) assigned to, as edited in the dialogs. */
export interface AssigneeChoice {
  kind: 'none' | 'user' | 'unit'
  userId?: string
  orgUnitId?: string
  label?: string
}

export function assigneeOf (task?: Task): AssigneeChoice {
  if (task?.assigneeUserId) {
    return { kind: 'user', userId: task.assigneeUserId, label: task.assigneeLabel }
  }
  if (task?.assigneeOrgUnitId) {
    return { kind: 'unit', orgUnitId: task.assigneeOrgUnitId, label: task.assigneeLabel }
  }
  return { kind: 'none' }
}

/** The request fields of an assignee choice. */
export function assigneeFields (a: AssigneeChoice): { assigneeUserId?: string, assigneeOrgUnitId?: string } {
  if (a.kind === 'user') {
    return { assigneeUserId: a.userId }
  }
  if (a.kind === 'unit') {
    return { assigneeOrgUnitId: a.orgUnitId }
  }
  return {}
}
