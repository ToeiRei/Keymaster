// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Days, as the clock of the browser has them.

/** The start of the day of a time. */
export function startOfDay(time: Date): Date {
  return new Date(time.getFullYear(), time.getMonth(), time.getDate())
}

/** Names a day the way a date field does, such as 2026-12-27. */
export function dayName(time: Date): string {
  const two = (n: number) => String(n).padStart(2, '0')
  return `${String(time.getFullYear()).padStart(4, '0')}-${two(time.getMonth() + 1)}-${two(time.getDate())}`
}

/** The start of the day with that name, undefined if it is none. */
export function dayOf(name: string): Date | undefined {
  const time = new Date(`${name}T00:00`)
  return Number.isNaN(time.getTime()) ? undefined : time
}

/** Adds counts up to days, by their names. */
export function perDay(counts: readonly { start: Date; count: number }[]): Map<string, number> {
  const days = new Map<string, number>()
  for (const { start, count } of counts) {
    const name = dayName(start)
    days.set(name, (days.get(name) ?? 0) + count)
  }
  return days
}
