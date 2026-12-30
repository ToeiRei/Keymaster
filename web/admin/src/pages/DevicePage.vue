<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// One device: what it is, what it did, and undoing that.
import { type AuditChange, dayName, dayOf, formatTime, perDay, type Rollback, startOfDay, t, timestampDate, timestampFromDate, useCall } from '@keymaster/shared'
import { computed, ref } from 'vue'
import { admin, guarded } from '../api'
import AuditDetails from '../AuditDetails.vue'
import AuditTable from '../AuditTable.vue'
import ErrorNote from '../ErrorNote.vue'
import { byItself, useRefresh } from '../refresh'
import { useRollback } from '../rollback'

const props = defineProps<{ id: string }>()
const id = computed(() => BigInt(props.id))

const { data, error, run: load } = useCall(async (options?: typeof byItself) => {
  const year = startOfDay(new Date())
  year.setFullYear(year.getFullYear() - 1)
  const [{ devices }, { sessions }, activity] = await Promise.all([
    guarded(admin.listDevices({}, options)),
    guarded(admin.listSessions({}, options)),
    guarded(admin.deviceActivity({ id: id.value, from: timestampFromDate(year) }, options)),
  ])
  const counts = activity.counts.flatMap((c) => (c.start ? [{ start: timestampDate(c.start), count: Number(c.count) }] : []))
  return {
    device: devices.find((d) => d.id === id.value),
    sessions: sessions.filter((s) => s.device === id.value),
    days: [...perDay(counts)].reverse(),
    kept: activity.keptSince && timestampDate(activity.keptSince),
  }
})
useRefresh(load)

const change = useCall((call: () => Promise<unknown>) => guarded(call()))
async function remove(name: string) {
  if (!confirm(t('admin.device_remove', name))) return
  if (await change.run(() => admin.removeDevice({ id: id.value }))) await load()
}

const day = ref(dayName(new Date()))
const since = computed(() => dayOf(day.value))
const { preview, done, error: failed, running, show, undo } = useRollback(
  { previewRollback: (r) => guarded(admin.previewRollback(r)), rollbackDevice: (r) => guarded(admin.rollbackDevice(r)) },
  id,
  since,
)
async function rollback() {
  await undo()
  await load()
}
// the list of entries starts over when there are more
const total = computed(() => data.value?.days.reduce((sum, [, count]) => sum + count, 0))
const first = computed(() => (data.value?.kept ? dayName(data.value.kept) : ''))
const changes = (r: Rollback): [string, AuditChange[]][] => [
  ['devices.rollback_undone', r.undone],
  ['devices.rollback_kept', r.kept],
]
</script>

<template>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />
  <template v-if="data?.device">
    <h1>{{ data.device.name }}</h1>
    <dl>
      <dt>{{ t('admin.state') }}</dt>
      <dd>{{ t(data.device.removed ? 'devices.state_removed' : data.device.locked ? 'devices.state_locked' : 'devices.state_active') }}<template v-if="data.sessions.length">, {{ t('admin.online') }}</template></dd>
      <dt>{{ t('admin.last_seen') }}</dt>
      <dd>{{ data.device.lastSeen ? formatTime(timestampDate(data.device.lastSeen)) : t('devices.never') }} {{ data.device.lastAddress }}</dd>
      <dt>{{ t('devices.col_fingerprint') }}</dt>
      <dd><code>{{ data.device.fingerprint }}</code></dd>
      <dt>{{ t('admin.public_key') }}</dt>
      <dd><code>{{ data.device.publicKey }}</code></dd>
    </dl>
    <button v-if="!data.device.removed" type="button" @click="remove(data.device.name)">{{ t('admin.remove') }}</button>

    <h2>{{ t('devices.rollback') }}</h2>
    <p>{{ t('devices.rollback_hint') }} <template v-if="data.kept">{{ t('admin.rollback_kept_since', formatTime(data.kept)) }}</template></p>
    <form @submit.prevent="show">
      <label>{{ t('admin.rollback_since') }} <input v-model="day" type="date" :min="first" :max="dayName(new Date())" required /></label>
      <button :disabled="running">{{ t('admin.preview') }}</button>
    </form>
    <ErrorNote :text="failed" />
    <template v-if="preview">
      <template v-for="[title, list] in changes(preview)" :key="title">
        <h3 v-if="list.length">{{ t(title) }}</h3>
        <AuditDetails :changes="list" />
      </template>
      <template v-if="preview.onHosts.length">
        <h3>{{ t('devices.rollback_hosts') }}</h3>
        <AuditTable :entries="preview.onHosts" />
      </template>
      <button v-if="preview.undone.length" type="button" :disabled="running" @click="rollback">{{ t('devices.rollback') }}</button>
      <p v-else>{{ t('devices.rollback_nothing') }}</p>
    </template>
    <p v-if="done" role="status">
      {{ t('devices.rollback_done', done.undone.length) }}
      <template v-if="done.accounts.length">{{ t('devices.rollback_deploy', done.accounts.length) }}</template>
    </p>

    <h2>{{ t('admin.device_did', data.device.name) }}</h2>
    <p v-if="!data.days.length">{{ t('admin.activity_none') }}</p>
    <template v-else>
      <ul>
        <li v-for="[name, count] in data.days" :key="name">
          <button v-if="name >= first" type="button" @click="day = name">{{ name }}</button>
          <template v-else>{{ name }}</template>: {{ count }}
        </li>
      </ul>
      <AuditTable :key="`${id} ${total}`" :device="id" />
    </template>
  </template>
</template>
