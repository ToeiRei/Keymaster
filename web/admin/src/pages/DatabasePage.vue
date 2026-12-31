<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The server's database, and moving to another one.
import { type CheckDatabaseResponse, formatTime, JobKind, t, timestampDate, useCall } from '@keymaster/shared'
import { computed, ref, watch } from 'vue'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'
import JobNote from '../JobNote.vue'
import { withPassword } from '../password'
import { byItself, useRefresh } from '../refresh'

const { data, error, run: load } = useCall(async (options?: typeof byItself) => {
  const [{ job }, database] = await Promise.all([guarded(admin.getJob({}, options)), guarded(admin.getDatabase({}, options))])
  return { job, database }
})
const database = computed(() => data.value?.database)
const job = computed(() => data.value?.job)
const running = computed(() => !!job.value && !job.value.ended)
useRefresh(load, () => running.value)

const size = (bytes: bigint) => `${(Number(bytes) / 1024 / 1024).toFixed(1)} MiB`

const examples: Record<string, string> = {
  sqlite: '/data/keymaster.db',
  postgres: 'postgres://keymaster:secret@db/keymaster',
  mysql: 'keymaster:secret@tcp(db:3306)/keymaster?parseTime=true',
}
const type = ref('postgres')
const dsn = ref('')
const found = ref<CheckDatabaseResponse>()
// what was tested is what moves
watch([type, dsn], () => (found.value = undefined))

const action = useCall((call: () => Promise<unknown>) => call())
const busy = computed(() => running.value || action.running.value)

async function test() {
  const target = { type: type.value, dsn: dsn.value }
  found.value = undefined
  await action.run(async () => {
    const answer = await withPassword(() => guarded(admin.checkDatabase(target)))
    if (type.value === target.type && dsn.value === target.dsn) found.value = answer
  })
}
async function move() {
  const target = { type: type.value, dsn: dsn.value }
  if (!found.value?.unused || !confirm(t('admin.database_confirm', found.value.place))) return
  if (await action.run(() => withPassword(() => guarded(admin.moveDatabase(target))))) dsn.value = ''
  await load()
}
</script>

<template>
  <h1>{{ t('admin.database') }}</h1>
  <ErrorNote :text="error" />
  <ErrorNote :text="action.error.value" />
  <JobNote v-if="job && (running || job.kind === JobKind.MOVE)" :job="job" />

  <template v-if="database">
    <dl>
      <dt>{{ t('admin.database_type') }}</dt>
      <dd>{{ database.type }}</dd>
      <dt>{{ t('admin.database_place') }}</dt>
      <dd><code>{{ database.place }}</code></dd>
      <dt>{{ t('admin.database_size') }}</dt>
      <dd>{{ size(database.size) }}</dd>
      <dt>{{ t('admin.database_schema') }}</dt>
      <dd>{{ database.migration }}</dd>
      <dt>{{ t('admin.database_response') }}</dt>
      <dd>{{ (Number(database.responseMicros) / 1000).toFixed(1) }} ms</dd>
      <dt>{{ t('admin.database_maintained') }}</dt>
      <dd>
        {{ database.maintained ? formatTime(timestampDate(database.maintained)) : t('devices.never') }}
        <RouterLink to="/maintenance">{{ t('admin.maintenance') }}</RouterLink>
      </dd>
    </dl>

    <h2 id="move" tabindex="-1">{{ t('admin.database_move') }}</h2>
    <p>{{ t('admin.database_move_hint') }}</p>
    <p v-if="database.fixedBy"><strong>{{ t('admin.database_fixed', database.fixedBy) }}</strong></p>
    <p v-if="database.container"><strong>{{ t('admin.database_container') }}</strong></p>
    <form @submit.prevent="test">
      <label>
        {{ t('admin.database_type') }}
        <select v-model="type">
          <option v-for="name in database.types" :key="name">{{ name }}</option>
        </select>
      </label>
      <label>
        {{ t('admin.database_dsn', examples[type] ?? '') }}
        <input v-model="dsn" type="password" autocomplete="off" required />
      </label>
      <button :disabled="busy">{{ t('admin.database_test') }}</button>
      <button type="button" :disabled="busy || !found?.unused || !!database.fixedBy" @click="move">{{ t('admin.database_move') }}</button>
    </form>
    <p v-if="found" role="status">{{ t(found.unused ? 'admin.database_unused' : 'admin.database_used', found.place) }}</p>
  </template>
</template>
