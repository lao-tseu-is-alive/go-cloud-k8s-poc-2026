import type { Task } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { canRewrite } from '../taskForm'

/** A pending manual task created by Bruno and assigned to Emma. */
function task (fields: Partial<Task> = {}): Task {
  return {
    id: 't1', caseId: 'c1', title: 'Préparer la décision', status: 'TASK_STATUS_OPEN',
    origin: 'TASK_ORIGIN_MANUAL', createdBy: 'bruno', assigneeUserId: 'emma', ...fields,
  }
}

describe('who may rewrite a task (GLD-099)', () => {
  it('lets its creator or a manager of the case rewrite it', () => {
    expect(canRewrite(task(), 'bruno', false)).toBe(true)
    expect(canRewrite(task(), 'carla', true)).toBe(true)
  })

  it('does not let its assignee alone rewrite it', () => {
    expect(canRewrite(task(), 'emma', false)).toBe(false)
    expect(canRewrite(task(), undefined, false)).toBe(false)
  })

  it('never offers a closed or a circulation task', () => {
    expect(canRewrite(task({ status: 'TASK_STATUS_DONE' }), 'bruno', true)).toBe(false)
    expect(canRewrite(task({ origin: 'TASK_ORIGIN_CIRCULATION' }), 'bruno', true)).toBe(false)
  })

  it('treats a task from an accepted AI proposal as a manual one', () => {
    expect(canRewrite(task({ origin: 'TASK_ORIGIN_AI' }), 'emma', true)).toBe(true)
  })
})
