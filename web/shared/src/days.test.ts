// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { afterEach, expect, test, vi } from 'vitest'
import { dayName, dayOf, perDay, startOfDay } from './days'

afterEach(() => vi.unstubAllEnvs())

test.each([
  ['UTC', '2026-12-26T00:00:00.000Z'],
  ['Europe/Berlin', '2026-12-25T23:00:00.000Z'],
  ['Asia/Kathmandu', '2026-12-25T18:15:00.000Z'],
  ['America/Los_Angeles', '2026-12-26T08:00:00.000Z'],
])('days are those of %s', (zone, start) => {
  vi.stubEnv('TZ', zone)
  expect(dayOf('2026-12-26')?.toISOString()).toBe(start)
  const first = new Date(start)
  const before = new Date(first.getTime() - 15 * 60_000)
  expect(startOfDay(first)).toEqual(first)
  expect(dayName(before)).toBe('2026-12-25')
  expect([...perDay([{ start: before, count: 1 }, { start: first, count: 2 }, { start: new Date(first.getTime() + 3_600_000), count: 3 }])]).toEqual([
    ['2026-12-25', 1],
    ['2026-12-26', 5],
  ])
})

test('an empty date field is no day', () => {
  expect(dayOf('')).toBeUndefined()
})
