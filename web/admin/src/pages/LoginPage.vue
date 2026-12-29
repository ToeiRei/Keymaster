<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The login with the server's password. Links log in before, see main.ts.
import { describeError, t, useCall } from '@keymaster/shared'
import { computed, ref } from 'vue'
import { admin, loggedIn, loginError } from '../api'
import ErrorNote from '../ErrorNote.vue'
import { router } from '../router'
import { passkeysEnabled, signInWithPasskey, supportsPasskeys } from '../passkeys'

const password = ref('')
const passkeys = ref(false)
const passkeyLogin = useCall(signInWithPasskey)
if (supportsPasskeys) void passkeysEnabled().then((enabled) => { passkeys.value = enabled }).catch(() => {})

const login = useCall(() => admin.login({ with: { case: 'password', value: password.value } }))
const why = computed(() => passkeyLogin.error.value || login.error.value || (loginError.value ? describeError(loginError.value) : ''))

async function submit() {
  loginError.value = undefined
  passkeyLogin.error.value = ''
  if (await login.run()) {
    loggedIn.value = true
    await router.replace('/')
  }
  password.value = ''
}
async function submitPasskey() {
  loginError.value = undefined
  login.error.value = ''
  if (await passkeyLogin.run()) {
    loggedIn.value = true
    await router.replace('/')
  }
}
</script>

<template>
  <h1>{{ t('admin.login') }}</h1>
  <p>{{ t('admin.login_hint') }}</p>
  <pre>keymaster server admin</pre>
  <form @submit.prevent="submit">
    <!-- for password managers -->
    <input type="text" autocomplete="username" value="admin" hidden readonly />
    <label>{{ t('devices.password') }} <input v-model="password" type="password" autocomplete="current-password" required /></label>
    <button :disabled="login.running.value || passkeyLogin.running.value">{{ t('admin.login') }}</button>
  </form>
  <button v-if="passkeys" type="button" :disabled="login.running.value || passkeyLogin.running.value" @click="submitPasskey">
    {{ t('admin.passkey_login') }}
  </button>
  <ErrorNote :text="why" />
</template>
