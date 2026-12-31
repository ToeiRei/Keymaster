<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Asks before a client is removed, and offers to undo its changes as well.
import { t } from '@keymaster/shared'
import { onMounted, useTemplateRef } from 'vue'

defineProps<{ name: string }>()
const emit = defineEmits<{ remove: [undo: boolean]; close: [] }>()
const dialog = useTemplateRef('dialog')
onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" aria-labelledby="remove-title" @close="emit('close')">
    <h1 id="remove-title">{{ t('admin.client_remove', name) }}</h1>
    <p>{{ t('admin.client_remove_hint') }}</p>
    <p>{{ t('admin.client_remove_lost') }}</p>
    <p>
      {{ t('admin.client_remove_password') }} <RouterLink to="/#password">{{ t('admin.password_change') }}</RouterLink>
    </p>
    <div class="dialog-buttons below">
      <button type="button" class="danger" @click="emit('remove', true)">{{ t('admin.client_remove_undo') }}</button>
      <button type="button" @click="emit('remove', false)">{{ t('admin.client_remove_only') }}</button>
      <button type="button" class="quiet" autofocus @click="dialog?.close()">{{ t('crud.btn_cancel') }}</button>
    </div>
  </dialog>
</template>

<style scoped>
p {
  margin-top: 12px;
}
.dialog-buttons {
  margin-top: 24px;
}
</style>
