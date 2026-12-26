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

const password = ref('')
const login = useCall(() => admin.login({ with: { case: 'password', value: password.value } }))
const why = computed(() => login.error.value || (loginError.value ? describeError(loginError.value) : ''))

async function submit() {
  loginError.value = undefined
  if (await login.run()) {
    loggedIn.value = true
    await router.replace('/')
  }
  password.value = ''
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
    <button :disabled="login.running.value">{{ t('admin.login') }}</button>
  </form>
  <ErrorNote :text="why" />
</template>
