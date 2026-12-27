<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The paired devices: add, unlock, remove, and undo what one did.
import { type AuditChange, type Device, durationFromMs, formatTime, type Rollback, t, timestampDate, useCall } from '@keymaster/shared'
import { ref } from 'vue'
import { admin, guarded } from '../api'
import AuditDetails from '../AuditDetails.vue'
import ErrorNote from '../ErrorNote.vue'

const { data: devices, error, run: load } = useCall(async () => (await guarded(admin.listDevices({}))).devices)
void load()

const name = ref('')
const key = ref('')
const add = useCall(() => guarded(admin.addDevice({ name: name.value, publicKey: key.value })))
async function submit() {
  if (await add.run()) {
    name.value = key.value = ''
    await load()
  }
}

const change = useCall((call: () => Promise<unknown>) => guarded(call()))
async function unlock(d: Device) {
  if (await change.run(() => admin.unlockDevice({ id: d.id }))) await load()
}
async function remove(d: Device) {
  if (!confirm(t('admin.device_remove', d.name))) return
  if (await change.run(() => admin.removeDevice({ id: d.id }))) await load()
}

const hours = ref(24)
const undoing = ref<Device>()
const preview = ref<Rollback>()
const done = ref<Rollback>()
const within = () => durationFromMs(hours.value * 3_600_000)
async function show(d: Device) {
  undoing.value = d
  preview.value = done.value = undefined
  await change.run(async () => {
    preview.value = await admin.previewRollback({ id: d.id, within: within() })
  })
}
async function rollback(d: Device) {
  await change.run(async () => {
    done.value = await admin.rollbackDevice({ id: d.id, within: within() })
    preview.value = undefined
  })
  await load()
}

const state = (d: Device) => t(d.removed ? 'devices.state_removed' : d.locked ? 'devices.state_locked' : 'devices.state_active')
const changes = (r: Rollback): [string, AuditChange[]][] => [
  ['devices.rollback_undone', r.undone],
  ['devices.rollback_kept', r.kept],
]
</script>

<template>
  <h1>{{ t('devices.entity_plural') }}</h1>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />
  <table v-if="devices">
    <thead>
      <tr>
        <th>{{ t('admin.name') }}</th>
        <th>{{ t('admin.state') }}</th>
        <th>{{ t('admin.last_seen') }}</th>
        <th>{{ t('admin.address') }}</th>
        <th>{{ t('devices.col_fingerprint') }}</th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="d in devices" :key="String(d.id)">
        <td>{{ d.name }}</td>
        <td>{{ state(d) }}</td>
        <td>{{ d.lastSeen ? formatTime(timestampDate(d.lastSeen)) : t('devices.never') }}</td>
        <td>{{ d.lastAddress }}</td>
        <td><code>{{ d.fingerprint }}</code></td>
        <td>
          <button v-if="d.locked && !d.removed" type="button" @click="unlock(d)">{{ t('devices.unlock') }}</button>
          <button v-if="!d.removed" type="button" @click="remove(d)">{{ t('admin.remove') }}</button>
          <button type="button" @click="show(d)">{{ t('devices.rollback') }}</button>
        </td>
      </tr>
    </tbody>
  </table>

  <section v-if="undoing">
    <h2>{{ t('devices.rollback') }}: {{ undoing.name }}</h2>
    <form @submit.prevent="show(undoing)">
      <label>{{ t('devices.rollback_hours') }} <input v-model.number="hours" type="number" min="1" required /></label>
      <button :disabled="change.running.value">{{ t('admin.preview') }}</button>
    </form>
    <p>{{ t('devices.rollback_hint') }}</p>
    <template v-if="preview">
      <template v-for="[title, list] in changes(preview)" :key="title">
        <h3 v-if="list.length">{{ t(title) }}</h3>
        <AuditDetails :changes="list" />
      </template>
      <template v-if="preview.onHosts.length">
        <h3>{{ t('devices.rollback_hosts') }}</h3>
        <ul>
          <li v-for="e in preview.onHosts" :key="String(e.id)">
            {{ e.timestamp ? formatTime(timestampDate(e.timestamp)) : '' }} {{ t(`audit.action.${e.action}`) }} <AuditDetails :details="e.details" />
          </li>
        </ul>
      </template>
      <button v-if="preview.undone.length" type="button" :disabled="change.running.value" @click="rollback(undoing)">{{ t('devices.rollback') }}</button>
      <p v-else>{{ t('devices.rollback_nothing') }}</p>
    </template>
    <p v-if="done" role="status">
      {{ t('devices.rollback_done', done.undone.length) }}
      <template v-if="done.accounts.length">{{ t('devices.rollback_deploy', done.accounts.length) }}</template>
    </p>
  </section>

  <h2>{{ t('admin.device_add') }}</h2>
  <form @submit.prevent="submit">
    <label>{{ t('admin.name') }} <input v-model="name" maxlength="64" required /></label>
    <label>{{ t('admin.public_key') }} <textarea v-model="key" rows="3" placeholder="ssh-ed25519 AAAA…" required></textarea></label>
    <button :disabled="add.running.value">{{ t('admin.device_add') }}</button>
  </form>
  <ErrorNote :text="add.error.value" />
</template>
