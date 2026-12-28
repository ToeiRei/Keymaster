<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Who uses the server now, and what they keep others from changing.
import { formatTime, type Lock, type Session, t, textOf, timestampDate, useCall } from '@keymaster/shared'
import { onUnmounted } from 'vue'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'

const { data, error, run: load } = useCall(async () => {
  const [{ sessions }, { locks }] = await Promise.all([guarded(admin.listSessions({})), guarded(admin.listLocks({}))])
  return { sessions, locks }
})
void load()
const timer = setInterval(() => void load(), 5000)
onUnmounted(() => clearInterval(timer))

const change = useCall((call: () => Promise<unknown>) => guarded(call()))
async function end(s: Session) {
  if (!confirm(t('admin.session_end', s.user))) return
  if (await change.run(() => admin.endSession({ id: s.id }))) await load()
}
async function free(l: Lock) {
  if (!confirm(t('admin.lock_break', textOf(l.what), l.holder))) return
  if (await change.run(() => admin.breakLock({ id: l.id }))) await load()
}
</script>

<template>
  <h1>{{ t('admin.sessions') }}</h1>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />
  <table v-if="data">
    <thead>
      <tr>
        <th>{{ t('admin.user') }}</th>
        <th>{{ t('admin.address') }}</th>
        <th>{{ t('admin.program') }}</th>
        <th>{{ t('admin.since') }}</th>
        <th>{{ t('admin.operations') }}</th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="s in data.sessions" :key="String(s.id)">
        <td>{{ s.user }}</td>
        <td>{{ s.address }}</td>
        <td>{{ s.referer }}</td>
        <td>{{ s.since ? formatTime(timestampDate(s.since)) : '' }}</td>
        <td>{{ s.operations }}</td>
        <td>
          <span v-if="s.own">{{ t('admin.session_own') }}</span>
          <button v-else type="button" @click="end(s)">{{ t('admin.end') }}</button>
        </td>
      </tr>
    </tbody>
  </table>

  <h2>{{ t('admin.locks') }}</h2>
  <table v-if="data?.locks.length">
    <thead>
      <tr>
        <th>{{ t('admin.lock_what') }}</th>
        <th>{{ t('admin.lock_holder') }}</th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="l in data.locks" :key="String(l.id)">
        <td>{{ textOf(l.what) }}</td>
        <td>{{ l.holder }}</td>
        <td>
          <button v-if="l.id" type="button" @click="free(l)">{{ t('admin.end') }}</button>
          <span v-else>{{ t('admin.lock_operation') }}</span>
        </td>
      </tr>
    </tbody>
  </table>
  <p v-else-if="data">{{ t('admin.locks_none') }}</p>
</template>
