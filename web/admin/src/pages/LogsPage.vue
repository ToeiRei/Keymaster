<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The server's log file, a day at a time.
import { formatTime, type ListLogsResponse, type LogEntry, t, timestampDate, useCall } from '@keymaster/shared'
import { ref } from 'vue'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'

const day = ref('')
const level = ref('INFO')
const text = ref('')
const page = ref<ListLogsResponse>()
const entries = ref<LogEntry[]>([])
let asked = 0

const { error, run: load } = useCall(async (before: bigint) => {
  const now = ++asked
  const found = await guarded(admin.listLogs({ day: day.value, level: level.value, text: text.value, before, limit: 100n }))
  // an answer to what is not asked anymore
  if (now !== asked) return
  entries.value = before ? [...entries.value, ...found.entries] : found.entries
  page.value = found
  day.value = found.day
})
void load(0n)
</script>

<template>
  <h1>{{ t('admin.logs') }}</h1>
  <ErrorNote :text="error" />
  <p v-if="page && !page.file">{{ t('admin.logs_no_file') }}</p>
  <template v-else-if="page">
    <form @submit.prevent="load(0n)">
      <label>
        {{ t('admin.logs_day') }}
        <select v-model="day" @change="load(0n)">
          <option v-for="d in page.days" :key="d">{{ d }}</option>
        </select>
      </label>
      <label>
        {{ t('admin.logs_level') }}
        <select v-model="level" @change="load(0n)">
          <option v-for="l in ['DEBUG', 'INFO', 'WARN', 'ERROR']" :key="l">{{ l }}</option>
        </select>
      </label>
      <label>{{ t('admin.logs_text') }} <input v-model="text" type="search" /></label>
      <button>{{ t('admin.apply') }}</button>
    </form>
    <p v-if="!entries.length">{{ t('admin.logs_none') }}</p>
    <table v-else>
      <tbody>
        <tr v-for="(e, i) in entries" :key="i">
          <td>{{ e.time ? formatTime(timestampDate(e.time)) : '' }}</td>
          <td>{{ e.level }}</td>
          <td>
            {{ e.message }}
            <small v-for="f in e.fields" :key="f.name">{{ ` ${f.name}=${f.value}` }}</small>
          </td>
        </tr>
      </tbody>
    </table>
    <button v-if="page.next" type="button" @click="load(page.next)">{{ t('admin.more') }}</button>
  </template>
</template>
