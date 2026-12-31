// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { expect, test, vi } from 'vitest'
import { fold, matches, rank, termsOf, typo } from './match'

vi.mock('@keymaster/shared', () => ({
  t: (id: string) => ({ 'admin.find_same': 'löschen entfernen delete; passwort kennwort; gerät laptop client', 'admin.find_noise': 'wie ich mein ein der' })[id] ?? id,
}))

const found = (query: string, title: string, words?: string) => rank(termsOf(query), title, words) > 0

test('accents and case do not matter', () => {
  expect(fold('Größe Äpfel')).toBe('grosse apfel')
  expect(found('grosse', 'Größe')).toBe(true)
})

test('words that mean the same find each other, also with other ends', () => {
  expect(found('Kennwort', 'Passwort ändern')).toBe(true)
  expect(found('entfernte', 'Client löschen')).toBe(true)
  expect(found('Kennwort', 'Client löschen')).toBe(false)
})

test('a question may have words that tell nothing', () => {
  expect(termsOf('wie lösche ich mein Laptop').map((x) => x.text)).toEqual(['lösche', 'Laptop'])
  expect(termsOf('wie').map((x) => x.text)).toEqual(['wie'])
  expect(found('passwortwechsel', 'Passwort')).toBe(true)
})

test('typos are forgiven in long words only', () => {
  expect(typo('sicherugn', 'sicherung')).toBe(true)
  expect(typo('laptob', 'laptop')).toBe(true)
  expect(typo('web', 'wet')).toBe(false)
  expect(typo('laptop', 'tablet')).toBe(false)
})

test('the title counts more than further words, and rows need every word', () => {
  const terms = termsOf('backup')
  expect(rank(terms, 'Backup')).toBeGreaterThan(rank(terms, 'Restore', 'backup'))
  expect(matches(termsOf('root web'), 'root@web-01')).toBe(true)
  expect(matches(termsOf('root db'), 'root@web-01')).toBe(false)
})
