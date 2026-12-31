<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
import { t } from '@keymaster/shared'
import { ref } from 'vue'
import ErrorNote from './ErrorNote.vue'
import { addPasskey, listPasskeys, passkeysEnabled, removePasskey, supportsPasskeys, type Passkey } from './passkeys'

const enabled = ref(false)
const busy = ref(false)
const keys = ref<Passkey[]>([])
const name = ref('')
const password = ref('')
const error = ref('')
const status = ref('')

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  status.value = ''
  try {
    await action()
  } catch (cause) {
    error.value = (cause instanceof Error && cause.message) || t('admin.passkey_failed')
  } finally {
    busy.value = false
  }
}

async function refresh() {
  keys.value = await listPasskeys()
}

void run(async () => {
  enabled.value = await passkeysEnabled()
  if (enabled.value) await refresh()
})

function enroll() {
  const current = password.value
  password.value = ''
  void run(async () => {
    await addPasskey(name.value, current)
    name.value = ''
    await refresh()
    status.value = t('admin.passkey_added')
  })
}

function remove(id: string) {
  if (!window.confirm(t('admin.passkey_remove_confirm'))) return
  void run(async () => {
    await removePasskey(id)
    await refresh()
    status.value = t('admin.passkey_removed')
  })
}
</script>

<template>
  <section v-if="enabled" aria-labelledby="admin-passkeys">
    <h2 id="admin-passkeys" tabindex="-1">{{ t('admin.passkeys') }}</h2>
    <p v-if="!keys.length && !busy">{{ t('admin.passkey_empty') }}</p>
    <ul v-if="keys.length">
      <li v-for="key in keys" :key="key.id">
        {{ key.name }} · {{ new Date(key.created).toLocaleDateString() }}
        <button type="button" :disabled="busy" @click="remove(key.id)">{{ t('admin.passkey_remove') }}</button>
      </li>
    </ul>
    <form v-if="supportsPasskeys" @submit.prevent="enroll">
      <label>{{ t('admin.passkey_name') }} <input v-model="name" required maxlength="60" /></label>
      <input type="text" autocomplete="username" value="admin" hidden readonly />
      <label>{{ t('devices.password') }} <input v-model="password" type="password" autocomplete="current-password" required maxlength="256" /></label>
      <button :disabled="busy">{{ t('admin.passkey_add') }}</button>
    </form>
    <ErrorNote :text="error" />
    <p role="status">{{ status }}</p>
  </section>
</template>
