<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Asks for the server's password when an action needs it.
import { t, useCall } from '@keymaster/shared'
import { nextTick, ref, useTemplateRef, watch } from 'vue'
import { admin, guarded } from './api'
import ErrorNote from './ErrorNote.vue'
import { asking } from './password'

const dialog = useTemplateRef('dialog')
const password = ref('')
const { error, running, run } = useCall((value: string) => guarded(admin.unlock({ password: value })))

watch(asking, async (open) => {
  password.value = error.value = ''
  await nextTick()
  if (open) dialog.value?.showModal()
  else dialog.value?.close()
})
async function submit() {
  if (await run(password.value)) asking.value?.(true)
  password.value = ''
}
</script>

<template>
  <dialog ref="dialog" @cancel.prevent="asking?.(false)">
    <form @submit.prevent="submit">
      <p>{{ t('admin.password_ask') }}</p>
      <label>{{ t('admin.password') }} <input v-model="password" type="password" autocomplete="current-password" required autofocus /></label>
      <ErrorNote :text="error" />
      <button :disabled="running">{{ t('admin.continue') }}</button>
      <button type="button" @click="asking?.(false)">{{ t('crud.btn_cancel') }}</button>
    </form>
  </dialog>
</template>
