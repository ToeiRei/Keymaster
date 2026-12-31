// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The clients (devices, as the API calls them), and how much they changed.

import { dayName, type Device, perDay, type Session, startOfDay, timestampDate, timestampFromDate } from '@keymaster/shared'
import { ref } from 'vue'
import { admin, guarded } from './api'
import type { byItself } from './refresh'

/** How often a client changed something, by the names of the days. */
export type Days = Map<string, number>

export interface Client {
  device: Device
  /** Its sessions; none if it is not connected. */
  sessions: Session[]
}

/** What the clients are called, by their ids, as far as they were listed. */
export const names = ref(new Map<string, string>())

export async function listClients(options?: typeof byItself): Promise<Client[]> {
  const [{ devices }, { sessions }] = await Promise.all([guarded(admin.listDevices({}, options)), guarded(admin.listSessions({}, options))])
  names.value = new Map(devices.map((d) => [String(d.id), d.name]))
  return devices.map((device) => ({ device, sessions: sessions.filter((s) => s.device === device.id) }))
}

/** What a client changed within a year, and since which day that can be undone. */
export async function activityOf(id: bigint, options?: typeof byItself): Promise<{ days: Days; kept: string }> {
  const { counts, keptSince } = await guarded(admin.deviceActivity({ id, from: timestampFromDate(daysAgo(new Date(), 366)) }, options))
  return {
    days: perDay(counts.flatMap((c) => (c.start ? [{ start: timestampDate(c.start), count: Number(c.count) }] : []))),
    kept: dayName(keptSince ? timestampDate(keptSince) : new Date()),
  }
}

/** The start of the day n days before that of a time. */
export function daysAgo(time: Date, n: number): Date {
  const day = startOfDay(time)
  day.setDate(day.getDate() - n)
  return day
}

/** Adds up the last n days, today included. */
export function sumOf(days: Days, today: Date, n: number): number {
  const first = dayName(daysAgo(today, n - 1))
  let sum = 0
  for (const [name, count] of days) if (name >= first) sum += count
  return sum
}

/** How dark a day with that many changes is, 0 to 4. */
export const shade = (count: number) => (count === 0 ? 0 : count < 3 ? 1 : count < 5 ? 2 : count < 7 ? 3 : 4)

/** The last n weeks from Monday on, without the days still to come. */
export function lastWeeks(today: Date, n: number): Date[][] {
  const weekday = (today.getDay() + 6) % 7
  return Array.from({ length: n }, (_, week) => {
    const before = (n - 1 - week) * 7 + weekday
    return Array.from({ length: 7 }, (_, day) => before - day).flatMap((ago) => (ago < 0 ? [] : [daysAgo(today, ago)]))
  })
}

/** After how many days without a login a client counts as unused. */
const unusedAfter = 30

/** For how many days a client was not seen, 0 if that is not worth a word. */
export function unusedFor({ device, sessions }: Client, now: Date): number {
  if (device.removed || device.locked || sessions.length || !device.lastSeen) return 0
  const days = Math.floor((now.getTime() - timestampDate(device.lastSeen).getTime()) / 86_400_000)
  return days > unusedAfter ? days : 0
}

/** How the list was left, for coming back to it. */
export const range = ref(90)
export const withRemoved = ref(false)
