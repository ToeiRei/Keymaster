<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The audit entries about devices and the server.
import { type AuditLog, formatTime, hasText, t, timestampDate, useCall } from '@keymaster/shared'
import { ref } from 'vue'
import { admin, guarded } from '../api'
import AuditDetails from '../AuditDetails.vue'
import ErrorNote from '../ErrorNote.vue'

const entries = ref<AuditLog[]>([])
const next = ref(0n)
const { error, running, run: more } = useCall(async () => {
  const page = await guarded(admin.listActivity({ after: next.value, limit: 50n }))
  entries.value.push(...page.entries)
  next.value = page.next
})
void more()

const action = (e: AuditLog) => (hasText(`audit.action.${e.action}`) ? t(`audit.action.${e.action}`) : e.action)
</script>

<template>
  <h1>{{ t('admin.activity') }}</h1>
  <table>
    <thead>
      <tr>
        <th>{{ t('dashboard.log_col_time') }}</th>
        <th>{{ t('dashboard.log_col_action') }}</th>
        <th>{{ t('admin.user') }}</th>
        <th>{{ t('dashboard.log_col_details') }}</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="e in entries" :key="String(e.id)">
        <td>{{ e.timestamp ? formatTime(timestampDate(e.timestamp)) : '' }}</td>
        <td>{{ action(e) }}</td>
        <td>{{ e.hostuser }}@{{ e.hostname }}</td>
        <td><AuditDetails :details="e.details" /></td>
      </tr>
    </tbody>
  </table>
  <ErrorNote :text="error" />
  <button v-if="next" type="button" :disabled="running" @click="more()">{{ t('admin.more') }}</button>
</template>
