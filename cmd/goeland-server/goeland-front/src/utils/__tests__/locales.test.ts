import { describe, expect, it } from 'vitest'
import deCH from '@/locales/de-CH.json'
import en from '@/locales/en.json'
import frCH from '@/locales/fr-CH.json'
import { demoLocale } from '../demoLocale'

/**
 * Every interface language holds every message of the reference (fr-CH), with
 * the same placeholders and plural forms (GLD-083): a key added in one file
 * only, or a translation losing a {placeholder}, fails here.
 */

type Messages = { [key: string]: string | Messages }

function flatten (messages: Messages, prefix = ''): Map<string, string> {
  const out = new Map<string, string>()
  for (const [key, value] of Object.entries(messages)) {
    if (typeof value === 'string') {
      out.set(prefix + key, value)
    } else {
      for (const [k, v] of flatten(value, `${prefix}${key}.`)) {
        out.set(k, v)
      }
    }
  }
  return out
}

/** The placeholders and the number of plural forms of a message. */
function shape (message: string): string {
  const placeholders = (message.match(/\{[^}]*\}/g) ?? []).toSorted().join(',')
  return `${placeholders}|${message.split(' | ').length}`
}

const reference = flatten(frCH as Messages)

describe.each([['en', en], ['de-CH', deCH]])('locale %s', (_name, messages) => {
  const translated = flatten(messages as Messages)

  it('has exactly the keys of fr-CH', () => {
    expect([...reference.keys()].filter(k => !translated.has(k))).toEqual([])
    expect([...translated.keys()].filter(k => !reference.has(k))).toEqual([])
  })

  it('keeps the placeholders and plural forms of fr-CH', () => {
    const differ = [...reference].filter(([k, v]) => translated.has(k) && shape(v) !== shape(translated.get(k) ?? ''))
    expect(differ.map(([k]) => k)).toEqual([])
  })
})

describe('demoLocale', () => {
  it('opens a demo in the language of its data', () => {
    expect(demoLocale('fr')).toBe('fr-CH')
    expect(demoLocale('de')).toBe('de-CH')
    expect(demoLocale('en')).toBe('en')
  })
})
