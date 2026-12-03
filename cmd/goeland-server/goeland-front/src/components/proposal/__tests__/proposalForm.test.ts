import type { Proposal } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { reactive } from 'vue'
import { agentLabel, appliedContent, canDecide, editableContent } from '@/components/proposal/proposalForm'

function proposal (fields: Partial<Proposal> = {}): Proposal {
  return {
    id: 'p1', kind: 'PROPOSAL_KIND_TASK', status: 'PROPOSAL_STATUS_PROPOSED', proposedFor: 'bruno',
    proposed: { task: { taskTypeCode: 'OTHER', title: 'Relancer', description: '' } },
    ...fields,
  }
}

describe('canDecide', () => {
  it('offers a task to the person it was made for or a manager', () => {
    expect(canDecide(proposal(), 'bruno', false)).toBe(true)
    expect(canDecide(proposal(), 'emma', true)).toBe(true)
    expect(canDecide(proposal(), 'emma', false)).toBe(false)
  })
  it('keeps a circulation answer to its recipient', () => {
    const answer = proposal({ kind: 'PROPOSAL_KIND_CIRCULATION_ANSWER' })
    expect(canDecide(answer, 'bruno', false)).toBe(true)
    expect(canDecide(answer, 'emma', true)).toBe(false)
  })
  it('never offers a decided proposal or a timeline draft', () => {
    expect(canDecide(proposal({ status: 'PROPOSAL_STATUS_ACCEPTED' }), 'bruno', true)).toBe(false)
    expect(canDecide(proposal({ kind: 'PROPOSAL_KIND_TIMELINE_ENTRY' }), 'bruno', true)).toBe(false)
  })
})

describe('appliedContent', () => {
  it('sends nothing when the content is unchanged', () => {
    const p = proposal()
    expect(appliedContent(p, editableContent(p))).toBeUndefined()
  })
  it('copies a reactive proposal', () => {
    const p = reactive(proposal())
    expect(editableContent(p)).toEqual(proposal().proposed)
  })
  it('sends the edited content, without emptied fields', () => {
    const p = proposal()
    const edited = editableContent(p)
    edited.task!.title = 'Relancer par courrier'
    expect(appliedContent(p, edited)).toEqual({ task: { taskTypeCode: 'OTHER', title: 'Relancer par courrier' } })
    expect(p.proposed?.task?.title).toBe('Relancer')
  })
})

describe('agentLabel', () => {
  it('names the client and the declared model', () => {
    expect(agentLabel(proposal({ clientName: 'claude-ai', clientVersion: '0.1.0', declaredModel: 'm' }))).toBe('claude-ai 0.1.0 · m')
    expect(agentLabel(proposal({ channel: 'MCP' }))).toBe('MCP')
  })
})
