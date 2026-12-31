<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Pairs a client by its public key, then tells what to do on it.
import { t, useCall } from '@keymaster/shared'
import { onMounted, ref, useTemplateRef } from 'vue'
import { admin, guarded } from './api'
import ErrorNote from './ErrorNote.vue'

const emit = defineEmits<{ paired: []; close: [] }>()
const dialog = useTemplateRef('dialog')
onMounted(() => dialog.value?.showModal())

const name = ref('')
const key = ref('')
const done = ref('')
const fingerprint = ref('')
const { error, running, run } = useCall(() => guarded(admin.addDevice({ name: name.value.trim(), publicKey: key.value.trim() })))
async function submit() {
  if (!(await run())) return
  done.value = name.value.trim()
  emit('paired')
  fingerprint.value = (await guarded(admin.getStatus({}))).fingerprint
}
</script>

<template>
  <dialog ref="dialog" aria-labelledby="pair-title" @close="emit('close')">
    <form v-if="!done" @submit.prevent="submit">
      <div>
        <h1 id="pair-title">{{ t('admin.client_pair') }}</h1>
        <p>{{ t('admin.client_pair_hint') }}</p>
      </div>
      <label>{{ t('admin.name') }} <input v-model="name" maxlength="64" autocomplete="off" required autofocus /></label>
      <label>{{ t('admin.client_key') }} <textarea v-model="key" placeholder="ssh-ed25519 AAAA…" spellcheck="false" required></textarea></label>
      <ErrorNote :text="error" />
      <div class="dialog-buttons">
        <button type="button" @click="dialog?.close()">{{ t('crud.btn_cancel') }}</button>
        <button :disabled="running">{{ t('admin.pair') }}</button>
      </div>
    </form>
    <div v-else class="done">
      <h1 id="pair-title">{{ t('admin.client_paired', done) }}</h1>
      <p>{{ t('admin.client_paired_next') }}</p>
      <pre>{{ t('admin.client_paired_command') }}</pre>
      <template v-if="fingerprint">
        <p>{{ t('admin.client_paired_compare') }}</p>
        <code>{{ fingerprint }}</code>
      </template>
      <div class="dialog-buttons">
        <button type="button" class="primary" @click="dialog?.close()">{{ t('admin.done') }}</button>
      </div>
    </div>
  </dialog>
</template>

<style scoped>
.done {
  display: grid;
  gap: 12px;
}
pre {
  margin: 0;
  padding: 8px 12px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--soft);
  white-space: pre-wrap;
}
.dialog-buttons {
  margin-top: 8px;
}
</style>
