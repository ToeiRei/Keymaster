// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// What tables have in common: columns, and pages.

import { useCall } from '@keymaster/shared'
import { computed, ref, shallowRef, watch } from 'vue'

export type Value = string | number | Date | undefined

export interface Column<T> {
  id: string
  title: string
  /** What the column is sorted and searched by, and shows without a slot. */
  value?: (row: T) => Value
}

const stored = 'keymaster_page_size'
export const pageSizes = [10, 25, 50, 100]
const remembered = Number(localStorage.getItem(stored))

/** How many rows a page has, in all tables of this browser. */
export const pageSize = ref(pageSizes.includes(remembered) ? remembered : 25)
watch(pageSize, (n) => localStorage.setItem(stored, String(n)))

/** Compares values as people sort them: "web-2" before "web-10", nothing last. */
export function compare(a: Value, b: Value): number {
  if (a === undefined || a === '') return b === undefined || b === '' ? 0 : 1
  if (b === undefined || b === '') return -1
  if (typeof a === 'string' && typeof b === 'string') return a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' })
  return Number(a) - Number(b)
}

/** Pages of a list that the server continues from a cursor; 0 is its start. */
export function useCursor<T>(fetch: (cursor: bigint, limit: number) => Promise<{ rows: T[]; next: bigint } | undefined>) {
  const starts = ref([0n])
  const rows = shallowRef<T[]>()
  const next = ref(0n)
  let latest = 0
  const { error, running, run } = useCall(async (to: bigint[]) => {
    const mine = ++latest
    const found = await fetch(to.at(-1) ?? 0n, pageSize.value)
    // an answer to what is not asked anymore
    if (!found || mine !== latest) return
    ;[starts.value, rows.value, next.value] = [to, found.rows, found.next]
  })
  const restart = () => run([0n])
  watch(pageSize, restart)
  return {
    rows,
    error,
    running,
    page: computed(() => starts.value.length - 1),
    more: computed(() => next.value !== 0n),
    restart,
    go: (page: number) => run(page < starts.value.length ? starts.value.slice(0, page + 1) : [...starts.value, next.value]),
  }
}
