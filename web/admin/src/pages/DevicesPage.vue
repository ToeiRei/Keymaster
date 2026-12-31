<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The paired devices: add, lock, unlock and remove them.
import { type Device, formatTime, t, timestampDate, useCall } from '@keymaster/shared'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'
import { byItself, useRefresh } from '../refresh'

const { data, error, run: load } = useCall(async (options?: typeof byItself) => {
  const [{ devices }, { sessions }] = await Promise.all([guarded(admin.listDevices({}, options)), guarded(admin.listSessions({}, options))])
  return { devices, online: new Set(sessions.map((s) => s.device)) }
})
useRefresh(load)
const removed = ref(false)
const devices = computed(() => data.value?.devices.filter((d) => removed.value || !d.removed))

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
async function lock(d: Device) {
  if (await change.run(() => admin.lockDevice({ id: d.id }))) await load()
}
async function unlock(d: Device) {
  if (await change.run(() => admin.unlockDevice({ id: d.id }))) await load()
}
const router = useRouter()
async function remove(d: Device) {
  if (!confirm(t('admin.device_remove', d.name))) return
  // what it did can be undone there
  if (await change.run(() => admin.removeDevice({ id: d.id }))) await router.push(`/devices/${d.id}`)
}

const state = (d: Device) => t(d.removed ? 'devices.state_removed' : d.locked ? 'devices.state_locked' : 'devices.state_active')
</script>

<template>
  <h1>{{ t('devices.entity_plural') }}</h1>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />
  <template v-if="data">
    <p v-if="data.devices.every((d) => d.removed)">{{ t('admin.devices_none') }}</p>
    <p><input id="removed" v-model="removed" type="checkbox" /> <label class="inline" for="removed">{{ t('admin.devices_removed') }}</label></p>
  </template>
  <table v-if="devices?.length">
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
        <td><RouterLink :to="`/devices/${d.id}`">{{ d.name }}</RouterLink></td>
        <td>{{ state(d) }}<template v-if="data?.online.has(d.id)">, {{ t('admin.online') }}</template></td>
        <td>{{ d.lastSeen ? formatTime(timestampDate(d.lastSeen)) : t('devices.never') }}</td>
        <td>{{ d.lastAddress }}</td>
        <td><code>{{ d.fingerprint }}</code></td>
        <td>
          <RouterLink :to="`/devices/${d.id}`">{{ t('devices.rollback') }}</RouterLink>
          <button v-if="!d.locked && !d.removed" type="button" @click="lock(d)">{{ t('devices.lock') }}</button>
          <button v-if="d.locked && !d.removed" type="button" @click="unlock(d)">{{ t('devices.unlock') }}</button>
          <button v-if="!d.removed" type="button" @click="remove(d)">{{ t('admin.remove') }}</button>
        </td>
      </tr>
    </tbody>
  </table>

  <h2>{{ t('admin.device_add') }}</h2>
  <form @submit.prevent="submit">
    <label>{{ t('admin.name') }} <input v-model="name" maxlength="64" required /></label>
    <label>{{ t('admin.public_key') }} <textarea v-model="key" rows="3" placeholder="ssh-ed25519 AAAA…" required></textarea></label>
    <button :disabled="add.running.value">{{ t('admin.device_add') }}</button>
  </form>
  <ErrorNote :text="add.error.value" />
</template>
