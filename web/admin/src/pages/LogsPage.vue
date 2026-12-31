<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The server's log file, a day at a time.
import { formatTime, type ListLogsResponse, type LogEntry, t, timestampDate } from '@keymaster/shared'
import { onUnmounted, ref, shallowRef, watch } from 'vue'
import { admin, guarded } from '../api'
import DataTable from '../DataTable.vue'
import ErrorNote from '../ErrorNote.vue'
import Pager from '../Pager.vue'
import { useQuery } from '../query'
import SearchField from '../SearchField.vue'
import { type Column, useCursor } from '../table'

const day = ref('')
const level = ref('INFO')
const query = useQuery()
const answer = shallowRef<ListLogsResponse>()

const { rows, error, running, page, more, restart, go } = useCursor<LogEntry>(async (before, limit) => {
  const asked = [day.value, level.value, query.value].join('\n')
  const found = await guarded(admin.listLogs({ day: day.value, level: level.value, text: query.value.trim(), before, limit: BigInt(limit) }))
  if (asked !== [day.value, level.value, query.value].join('\n')) return undefined
  answer.value = found
  day.value = found.day
  return { rows: found.entries, next: found.next }
})
void restart()
let timer: ReturnType<typeof setTimeout> | undefined
watch(query, () => {
  clearTimeout(timer)
  timer = setTimeout(restart, 250)
})
onUnmounted(() => clearTimeout(timer))

const columns = (): Column<LogEntry>[] => [
  { id: 'time', title: t('dashboard.log_col_time') },
  { id: 'level', title: t('admin.logs_severity') },
  { id: 'message', title: t('admin.logs_message') },
]
const colors: Record<string, string> = { ERROR: 'bad', WARN: 'warn' }
</script>

<template>
  <div class="title"><h1>{{ t('admin.logs') }}</h1></div>
  <ErrorNote :text="error" />
  <p v-if="answer && !answer.file">{{ t('admin.logs_no_file') }}</p>
  <template v-else-if="answer">
    <div class="tools">
      <SearchField v-model="query" :label="t('admin.logs_find')" />
      <select v-model="day" :aria-label="t('admin.logs_day')" @change="restart">
        <option v-for="d in answer.days" :key="d">{{ d }}</option>
      </select>
      <select v-model="level" :aria-label="t('admin.logs_level')" @change="restart">
        <option v-for="l in ['DEBUG', 'INFO', 'WARN', 'ERROR']" :key="l" :value="l">{{ t('admin.logs_from', l) }}</option>
      </select>
    </div>
    <section class="card">
      <DataTable fixed :label="t('admin.logs')" :columns="columns()" :rows="rows ?? []" :row-key="(e) => String(rows?.indexOf(e))" :empty="t('admin.logs_none')">
        <template #time="{ row }"><span class="time">{{ row.time ? formatTime(timestampDate(row.time)) : '' }}</span></template>
        <template #level="{ row }"><span class="badge" :class="colors[row.level]">{{ row.level }}</span></template>
        <template #message="{ row }">
          {{ row.message }}
          <small v-for="f in row.fields" :key="f.name">{{ ` ${f.name}=${f.value}` }}</small>
        </template>
      </DataTable>
      <Pager :model-value="page" :more="more" :busy="running" @update:model-value="go" />
    </section>
  </template>
</template>

<style scoped>
.time {
  white-space: nowrap;
}
small {
  overflow-wrap: anywhere;
}
</style>
