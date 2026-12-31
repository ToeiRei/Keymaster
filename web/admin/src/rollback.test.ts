// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { create } from '@bufbuild/protobuf'
import { type Rollback, RollbackSchema, timestampDate } from '@keymaster/shared'
import { expect, test } from 'vitest'
import { ref } from 'vue'
import { type RollbackCalls, useRollback } from './rollback'

/** A server whose previews answer when told to. */
function server() {
  const waiting: (() => void)[] = []
  const undone: string[] = []
  const calls: RollbackCalls = {
    previewRollback: (r) =>
      new Promise<Rollback>((resolve) => waiting.push(() => resolve(create(RollbackSchema, { digest: `${r.id} ${timestampDate(r.since).getTime()}` })))),
    rollbackDevice: async (r) => {
      undone.push(`${r.id} ${timestampDate(r.since).getTime()} for ${r.digest}`)
      return create(RollbackSchema, {})
    },
  }
  return { calls, waiting, undone }
}

test('another time or device needs another preview', async () => {
  const s = server()
  const [id, since] = [ref(1n), ref<Date | undefined>(new Date(1000))]
  const r = useRollback(s.calls, id, since)
  for (const change of [() => (since.value = new Date(2000)), () => (id.value = 2n)]) {
    const shown = r.show()
    s.waiting.pop()?.()
    await shown
    expect(r.preview.value).toBeDefined()
    change()
    expect(r.preview.value).toBeUndefined()
    await r.undo()
  }
  expect(s.undone).toEqual([])
})

test('a late preview is not shown for another device', async () => {
  const s = server()
  const id = ref(1n)
  const r = useRollback(s.calls, id, ref(new Date(1000)))
  const first = r.show()
  id.value = 2n
  const second = r.show()
  s.waiting[1]?.()
  await second
  s.waiting[0]?.()
  await first
  expect(r.preview.value?.digest).toBe('2 1000')
  await r.undo()
  expect(s.undone).toEqual(['2 1000 for 2 1000'])
  expect(r.done.value).toBeDefined()
  // once is enough
  await r.undo()
  expect(s.undone).toHaveLength(1)
})
