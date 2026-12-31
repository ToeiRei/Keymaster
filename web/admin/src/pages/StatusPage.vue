<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// How the server is doing, and its password.
import { formatTime, t, timestampDate, useCall, type Warning, WarningKind } from '@keymaster/shared'
import { ref } from 'vue'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'
import { onlyForDevices, withPassword } from '../password'
import { byItself, useRefresh } from '../refresh'

const { data: status, error, run: load } = useCall((options?: typeof byItself) => guarded(admin.getStatus({}, options)))
useRefresh(load)

const warning = (w: Warning): string => {
  switch (w.kind) {
    case WarningKind.NO_PASSWORD:
      return t('admin.second_factor_unset')
    case WarningKind.NO_SECOND_FACTOR:
      return t('admin.second_factor_off')
    case WarningKind.NOT_ENCRYPTED:
      return t('admin.warning_not_encrypted')
    case WarningKind.DEVICE_LOCKED:
      return t('admin.warning_locked', w.device)
    case WarningKind.BACKUP_FAILED:
      return t('admin.warning_backup')
  }
  return ''
}

const password = ref('')
const again = ref('')
const note = ref('')
const change = useCall((value: string) => withPassword(() => guarded(admin.setServerPassword({ password: value }))))

async function setPassword() {
  note.value = ''
  if (password.value !== again.value) {
    change.error.value = t('devices.password_differs')
    return
  }
  const removed = password.value === ''
  if (removed && !confirm(t('admin.password_remove'))) return
  if (onlyForDevices(password.value) && !confirm(t('admin.password_devices_only'))) return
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
  <section v-if="status?.warnings.length">
    <h2>{{ t('admin.warnings') }}</h2>
    <ul>
      <li v-for="(w, i) in status.warnings" :key="i">
        <RouterLink v-if="w.kind === WarningKind.DEVICE_LOCKED" to="/clients">{{ warning(w) }}</RouterLink>
        <template v-else>{{ warning(w) }}</template>
      </li>
    </ul>
  </section>
  <p v-if="status && !status.devices"><RouterLink to="/clients">{{ t('admin.devices_none') }}</RouterLink></p>
  <dl v-if="status">
    <dt>{{ t('admin.version') }}</dt>
    <dd>{{ status.version }}</dd>
    <dt>{{ t('admin.since') }}</dt>
    <dd>{{ status.since ? formatTime(timestampDate(status.since)) : '' }}</dd>
    <template v-if="status.container">
      <dt>{{ t('admin.container') }}</dt>
      <dd>{{ t('admin.container_note') }}</dd>
    </template>
    <dt>{{ t('devices.fingerprint') }}</dt>
    <dd><code>{{ status.fingerprint }}</code></dd>
    <dt>{{ t('admin.second_factor') }}</dt>
    <dd>{{ t(!status.secondFactor ? 'admin.second_factor_off' : status.passwordSet ? 'admin.second_factor_on' : 'admin.second_factor_unset') }}</dd>
    <dt>{{ t('admin.user') }}</dt>
    <dd>{{ status.user }}</dd>
  </dl>

  <h2 id="password" tabindex="-1">{{ t('devices.password') }}</h2>
  <p>{{ t('devices.password_hint') }} {{ t('admin.password_hint') }}</p>
  <form @submit.prevent="setPassword">
    <label>{{ t('devices.password_new') }} <input v-model="password" type="password" autocomplete="new-password" /></label>
    <label>{{ t('devices.password_again') }} <input v-model="again" type="password" autocomplete="new-password" /></label>
    <button :disabled="change.running.value">{{ t('admin.apply') }}</button>
  </form>
  <ErrorNote :text="change.error.value" />
  <p v-if="note" role="status">{{ note }}</p>
</template>
