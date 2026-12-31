<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// What happened, page by page as the server has it.
import { type AuditLog, formatTime, t, timestampDate } from '@keymaster/shared'
import { onUnmounted, watch } from 'vue'
import { actionName, listActivity } from './activity'
import AuditDetails from './AuditDetails.vue'
import DataTable from './DataTable.vue'
import ErrorNote from './ErrorNote.vue'
import Pager from './Pager.vue'
import { type Column, useCursor } from './table'

const props = defineProps<{
  /** Only what this one did. */
  device?: bigint
  /** Everything, not only what is about clients and the server. */
  all?: boolean
  query?: string
}>()

const { rows, error, running, page, more, restart, go } = useCursor<AuditLog>(async (after, limit) => {
  const found = await listActivity({ ...props, after, limit })
  return { rows: found.entries, next: found.next }
})
void restart()
let timer: ReturnType<typeof setTimeout> | undefined
watch(
  () => [props.query, props.all],
  () => {
    clearTimeout(timer)
    timer = setTimeout(restart, 250)
  },
)
onUnmounted(() => clearTimeout(timer))

const columns = (): Column<AuditLog>[] => [
  { id: 'time', title: t('dashboard.log_col_time') },
  { id: 'action', title: t('dashboard.log_col_action') },
  { id: 'user', title: t('admin.user'), value: (e) => `${e.hostuser}@${e.hostname}` },
  { id: 'details', title: t('dashboard.log_col_details') },
]
</script>

<template>
  <ErrorNote :text="error" />
  <template v-if="rows">
    <DataTable fixed :label="t('admin.activity')" :columns="columns()" :rows="rows" :row-key="(e) => String(e.id)" :empty="t(more ? 'admin.search_further' : query ? 'admin.logs_none' : 'admin.activity_none')">
      <template #time="{ row }"><span class="time">{{ row.timestamp ? formatTime(timestampDate(row.timestamp)) : '' }}</span></template>
      <template #action="{ row }"><b>{{ actionName(row) }}</b></template>
      <template #details="{ row }"><AuditDetails :details="row.details" /></template>
    </DataTable>
    <Pager :model-value="page" :more="more" :busy="running" @update:model-value="go" />
  </template>
</template>

<style scoped>
.time {
  white-space: nowrap;
}
b {
  font-weight: 600;
}
</style>
