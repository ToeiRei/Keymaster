// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Finding things by what people call them: other words for the same, parts of
// words, words without accents, and typos. All of it happens in the browser.

import { t } from '@keymaster/shared'

const letters: Record<string, string> = { ß: 'ss', æ: 'ae', œ: 'oe', ø: 'o', þ: 'th', ð: 'th', ł: 'l' }

/** Makes texts comparable: small letters without accents. */
export const fold = (text: string) =>
  text
    .toLowerCase()
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replace(/[ßæœøþðł]/g, (c) => letters[c] ?? c)

const split = (text: string): string[] => fold(text).match(/[\p{L}\p{N}]+/gu) ?? []

/** A word somebody looks for, and the words that mean the same. */
export interface Term {
  text: string
  folded: string
  same: string[]
}

/** Splits a question into the words that matter. */
export function termsOf(query: string): Term[] {
  // texts of the language: groups of words that mean the same, and words that mean nothing
  const groups = t('admin.find_same').split(';').map(split)
  const noise = new Set(split(t('admin.find_noise')))
  const all = (query.match(/[^\s,;?!"]+/g) ?? []).map((text) => ({ text, folded: fold(text) }))
  const telling = all.filter(({ folded }) => !noise.has(folded))
  return (telling.length ? telling : all).slice(0, 10).map((term) => ({
    ...term,
    same: groups.filter((group) => group.some((word) => alike(term.folded, word))).flat(),
  }))
}

/** Whether two words are the same but for their ends, such as "lock" and "locked". */
function alike(a: string, b: string): boolean {
  if (a === b) return true
  let stem = 0
  while (stem < a.length && a[stem] === b[stem]) stem++
  const longer = Math.max(a.length, b.length)
  return stem >= 4 && longer - stem <= 3 && stem / longer >= 0.6
}

/** Whether a word is another one with a typo or two. */
export function typo(a: string, b: string): boolean {
  const allowed = Math.min(a.length, b.length) >= 8 ? 2 : Math.min(a.length, b.length) >= 5 ? 1 : 0
  if (!allowed || Math.abs(a.length - b.length) > allowed) return false
  let before: number[] = []
  let row = Array.from({ length: b.length + 1 }, (_, j) => j)
  for (let i = 1; i <= a.length; i++) {
    const next = [i]
    for (let j = 1; j <= b.length; j++) {
      const swap = a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1] ? (before[j - 2] ?? 9) + 1 : 9
      next[j] = Math.min((row[j] ?? 9) + 1, (next[j - 1] ?? 9) + 1, (row[j - 1] ?? 9) + (a[i - 1] === b[j - 1] ? 0 : 1), swap)
    }
    before = row
    row = next
  }
  return (row[b.length] ?? 9) <= allowed
}

/** How well a term fits a text, from 0 to 10. */
export function fit(term: Term, text: string): number {
  const folded = fold(text)
  const words = split(text)
  if (words.includes(term.folded)) return 10
  if (words.some((word) => word.startsWith(term.folded))) return 8
  if (term.folded.length > 1 && folded.includes(term.folded)) return 6
  if (words.some((word) => alike(term.folded, word))) return 7
  if (words.some((word) => term.same.some((same) => alike(same, word)))) return 5
  // German puts words together: "Passwortwechsel" is about a "Passwort"
  if (words.some((word) => word.length >= 5 && term.folded.includes(word))) return 4
  if (words.some((word) => typo(term.folded, word))) return 3
  return 0
}

/** Whether a text has everything looked for. */
export const matches = (terms: Term[], text: string) => terms.every((term) => fit(term, text) > 0)

/**
 * How well something with a title and further words answers a question, 0 if
 * it does not. A long question need not match in every word.
 */
export function rank(terms: Term[], title: string, words = ''): number {
  if (!terms.length) return 0
  const fits = terms.map((term) => Math.max(fit(term, title), fit(term, words) * 0.7))
  const hits = fits.filter((n) => n > 0).length
  if (hits * 2 <= terms.length && hits < terms.length) return 0
  return (fits.reduce((a, b) => a + b, 0) / terms.length) * (hits / terms.length)
}
