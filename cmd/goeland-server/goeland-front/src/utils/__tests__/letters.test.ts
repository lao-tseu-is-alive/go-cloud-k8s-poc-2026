import type { LetterField } from '@/api/types'
import { describe, expect, it } from 'vitest'
import { fieldLabel, fileNameWith, missingFieldLabels, noticeLabels } from '../letters'

const fields: LetterField[] = [
  { code: 'case.reference', label: 'Affaire : référence' },
  { code: 'trees[]', label: 'Arbres', isList: true },
  { code: 'trees[].name', label: 'Arbres : nom' },
]

describe('letters', () => {
  it('names a file with its extension once', () => {
    expect(fileNameWith('Préavis', 'docx')).toBe('Préavis.docx')
    expect(fileNameWith('Préavis v1.2', 'pdf')).toBe('Préavis v1.2.pdf')
    expect(fileNameWith('Préavis.PDF', 'pdf')).toBe('Préavis.PDF')
    expect(fileNameWith('  ', 'pdf')).toBe('document.pdf')
  })

  it('names the missing values of a refusal once each', () => {
    const refusal = 'operation not allowed in the current state: the case has no value for: '
      + 'Affaire : référence (case.reference), Arbres : nom, line 1 (trees[].name), Arbres : nom, line 2 (trees[].name), Autre (owner.name)'
    expect(missingFieldLabels(refusal, fields)).toEqual(['Affaire : référence', 'Arbres : nom', 'owner.name'])
    expect(missingFieldLabels('the case is closed (see its history)', fields)).toEqual([])
  })

  it('groups the notices by kind', () => {
    const notices = [
      { kind: 'LETTER_NOTICE_KIND_EMPTY', fieldCode: 'trees[]' },
      { kind: 'LETTER_NOTICE_KIND_SEVERAL', fieldCode: 'case.reference' },
    ] as const
    expect(noticeLabels(notices, 'LETTER_NOTICE_KIND_EMPTY', fields)).toEqual(['Arbres'])
    expect(noticeLabels(notices, 'LETTER_NOTICE_KIND_SEVERAL', fields)).toEqual(['Affaire : référence'])
    expect(fieldLabel('unknown', fields)).toBe('unknown')
  })
})
