// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Undoing what a device did: only what the preview on the page shows.

import { describeError, type Rollback, timestampFromDate } from '@keymaster/shared'
import { ref, shallowRef, watch, type Ref } from 'vue'

export interface RollbackCalls {
  previewRollback(r: { id: bigint; since: ReturnType<typeof timestampFromDate> }): Promise<Rollback>
  rollbackDevice(r: { id: bigint; since: ReturnType<typeof timestampFromDate>; digest: string }): Promise<Rollback>
}

/** Previews and undoes what the device did since a time. */
export function useRollback(calls: RollbackCalls, id: Ref<bigint>, since: Ref<Date | undefined>) {
  const preview = shallowRef<Rollback>()
  const done = shallowRef<Rollback>()
  const error = ref('')
  const running = ref(false)
  let shown: { id: bigint; since: ReturnType<typeof timestampFromDate> } | undefined
  let latest = 0

  function forget() {
    latest++
    preview.value = done.value = shown = undefined
    error.value = ''
    running.value = false
  }
  // a preview is for one device and one time
  watch([id, since], forget, { flush: 'sync' })

  async function run(call: () => Promise<void>, mine: number) {
    running.value = true
    try {
      await call()
    } catch (e) {
      if (mine === latest) error.value = describeError(e)
    } finally {
      if (mine === latest) running.value = false
    }
  }

  async function show() {
    if (!since.value) return
    forget()
    const mine = latest
    const asked = { id: id.value, since: timestampFromDate(since.value) }
    await run(async () => {
      const answer = await calls.previewRollback(asked)
      if (mine === latest) [preview.value, shown] = [answer, asked]
    }, mine)
  }

  async function undo() {
    if (!preview.value || !shown || running.value) return
    const [request, mine] = [{ ...shown, digest: preview.value.digest }, latest]
    error.value = ''
    await run(async () => {
      const answer = await calls.rollbackDevice(request)
      if (mine === latest) [done.value, preview.value, shown] = [answer, undefined, undefined]
    }, mine)
  }

  return { preview, done, error, running, show, undo }
}
