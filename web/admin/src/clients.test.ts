// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { create } from '@bufbuild/protobuf'
import { dayName, DeviceSchema, SessionSchema, timestampFromDate } from '@keymaster/shared'
import { expect, test, vi } from 'vitest'
import { lastWeeks, sumOf, unusedFor } from './clients'

// there is no server to connect to
vi.mock('./api', () => ({}))

test('weeks start on Monday and end today', () => {
  // a Thursday
  const today = new Date(2026, 11, 31, 15)
  const weeks = lastWeeks(today, 2).map((week) => week.map(dayName))
  expect(weeks).toEqual([
    ['2026-12-21', '2026-12-22', '2026-12-23', '2026-12-24', '2026-12-25', '2026-12-26', '2026-12-27'],
    ['2026-12-28', '2026-12-29', '2026-12-30', '2026-12-31'],
  ])
  expect(lastWeeks(new Date(2026, 11, 27), 1)[0]).toHaveLength(7)
  expect(lastWeeks(today, 53).flat().every((d) => d.getHours() === 0)).toBe(true)
})

test('a sum has today and the days before', () => {
  const days = new Map([
    ['2026-12-31', 1],
    ['2026-12-02', 10],
    ['2026-12-01', 100],
  ])
  expect(sumOf(days, new Date(2026, 11, 31, 23), 30)).toBe(11)
})

test('only a client that could log in counts as unused', () => {
  const now = new Date(2026, 11, 31)
  const lastSeen = timestampFromDate(new Date(2026, 9, 31))
  const client = (more: object, sessions: number) => ({ device: create(DeviceSchema, { lastSeen, ...more }), sessions: Array.from({ length: sessions }, () => create(SessionSchema)) })
  expect(unusedFor(client({}, 0), now)).toBe(61)
  expect(unusedFor(client({}, 1), now)).toBe(0)
  expect(unusedFor(client({ locked: true }, 0), now)).toBe(0)
  expect(unusedFor(client({ removed: true }, 0), now)).toBe(0)
  expect(unusedFor(client({ lastSeen: undefined }, 0), now)).toBe(0)
})
