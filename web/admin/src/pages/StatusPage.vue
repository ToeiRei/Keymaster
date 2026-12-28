<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// How the server is doing, and its password.
import { formatTime, t, timestampDate, useCall } from '@keymaster/shared'
import { ref } from 'vue'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'

const { data: status, error, run: load } = useCall(() => guarded(admin.getStatus({})))
void load()

const password = ref('')
const again = ref('')
const note = ref('')
const change = useCall((value: string) => guarded(admin.setServerPassword({ password: value })))

async function setPassword() {
  note.value = ''
  if (password.value !== again.value) {
    change.error.value = t('devices.password_differs')
    return
  }
  const removed = password.value === ''
  if (removed && !confirm(t('admin.password_remove'))) return
  if (await change.run(password.value)) {
    note.value = t(removed ? 'devices.password_removed' : 'devices.password_set')
    password.value = again.value = ''
    await load()
  }
}
</script>

<template>
  <h1>{{ t('admin.status') }}</h1>
  <ErrorNote :text="error" />
  <dl v-if="status">
    <dt>{{ t('admin.version') }}</dt>
    <dd>{{ status.version }}</dd>
    <dt>{{ t('admin.since') }}</dt>
    <dd>{{ status.since ? formatTime(timestampDate(status.since)) : '' }}</dd>
    <dt>{{ t('devices.fingerprint') }}</dt>
    <dd><code>{{ status.fingerprint }}</code></dd>
    <dt>{{ t('admin.second_factor') }}</dt>
    <dd>{{ t(!status.secondFactor ? 'admin.second_factor_off' : status.passwordSet ? 'admin.second_factor_on' : 'admin.second_factor_unset') }}</dd>
    <dt>{{ t('admin.user') }}</dt>
    <dd>{{ status.user }}</dd>
  </dl>

  <h2>{{ t('devices.password') }}</h2>
  <p>{{ t('devices.password_hint') }} {{ t('admin.password_hint') }}</p>
  <form @submit.prevent="setPassword">
    <label>{{ t('devices.password_new') }} <input v-model="password" type="password" autocomplete="new-password" /></label>
    <label>{{ t('devices.password_again') }} <input v-model="again" type="password" autocomplete="new-password" /></label>
    <button :disabled="change.running.value">{{ t('admin.apply') }}</button>
  </form>
  <ErrorNote :text="change.error.value" />
  <p v-if="note" role="status">{{ note }}</p>
</template>
