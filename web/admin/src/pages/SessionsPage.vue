<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Who uses the server now, and what they keep others from changing.
import { type Lock, type Session, t, textOf, timestampDate, useCall } from '@keymaster/shared'
import { admin, guarded } from '../api'
import DataTable from '../DataTable.vue'
import ErrorNote from '../ErrorNote.vue'
import { useQuery } from '../query'
import { byItself, useRefresh } from '../refresh'
import SearchField from '../SearchField.vue'
import type { Column } from '../table'

const { data, error, run: load } = useCall(async (options?: typeof byItself) => {
  const [{ sessions }, { locks }] = await Promise.all([guarded(admin.listSessions({}, options)), guarded(admin.listLocks({}, options))])
  return { sessions, locks }
})
useRefresh(load)

const change = useCall((call: () => Promise<unknown>) => guarded(call()))
async function end(s: Session) {
  if (!confirm(t('admin.session_end', s.user))) return
  if (await change.run(() => admin.endSession({ id: s.id }))) await load()
}
async function free(l: Lock) {
  if (!confirm(t('admin.lock_break', textOf(l.what), l.holder))) return
  if (await change.run(() => admin.breakLock({ id: l.id }))) await load()
}

const query = useQuery()
// functions, as the texts change with the language
const sessions = (): Column<Session>[] => [
  { id: 'user', title: t('admin.user'), value: (s) => s.user },
  { id: 'address', title: t('admin.address'), value: (s) => s.address },
  { id: 'program', title: t('admin.program'), value: (s) => s.referer },
  { id: 'since', title: t('admin.since'), value: (s) => (s.since ? timestampDate(s.since) : undefined) },
  { id: 'operations', title: t('admin.operations'), value: (s) => Number(s.operations) },
  { id: 'end', title: '' },
]
const locks = (): Column<Lock>[] => [
  { id: 'what', title: t('admin.lock_what'), value: (l) => textOf(l.what) },
  { id: 'holder', title: t('admin.lock_holder'), value: (l) => l.holder },
  { id: 'end', title: '' },
]
</script>

<template>
  <div class="title"><h1>{{ t('admin.sessions') }}</h1></div>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />
  <template v-if="data">
    <div class="tools"><SearchField v-model="query" :label="t('admin.sessions_find')" /></div>
    <section class="card">
      <DataTable :label="t('admin.sessions')" :columns="sessions()" :rows="data.sessions" :row-key="(s) => String(s.id)" :query="query" :empty="t('admin.logs_none')">
        <template #end="{ row }">
          <span v-if="row.own" class="badge">{{ t('admin.session_own') }}</span>
          <button v-else type="button" @click="end(row)">{{ t('admin.end') }}</button>
        </template>
      </DataTable>
    </section>

    <h2 id="locks" tabindex="-1">{{ t('admin.locks') }}</h2>
    <section class="card">
      <DataTable :label="t('admin.locks')" :columns="locks()" :rows="data.locks" :row-key="(l) => `${l.id} ${l.holder} ${textOf(l.what)}`" :query="query" :empty="t(data.locks.length ? 'admin.logs_none' : 'admin.locks_none')">
        <template #end="{ row }">
          <button v-if="row.id" type="button" @click="free(row)">{{ t('admin.end') }}</button>
          <span v-else>{{ t('admin.lock_operation') }}</span>
        </template>
      </DataTable>
    </section>
  </template>
</template>

<style scoped>
h2 {
  margin: 28px 0 12px;
}
</style>
