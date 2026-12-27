<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Backups, restoring them, and work on everything at once.
import { errorText, formatTime, type Job, JobKind, JobSchema, messageOf, post, t, timestampDate, useCall } from '@keymaster/shared'
import { computed, ref } from 'vue'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'
import { withPassword } from '../password'
import { byItself, useRefresh } from '../refresh'

const { data, error, run: load } = useCall(async (options?: typeof byItself) => {
  const [{ job }, status] = await Promise.all([guarded(admin.getJob({}, options)), guarded(admin.getStatus({}, options))])
  return { job, status }
})
const job = computed(() => data.value?.job)
const running = computed(() => !!job.value && !job.value.ended)
useRefresh(load, () => running.value)
const action = useCall((call: () => Promise<unknown>) => call())
const busy = computed(() => running.value || action.running.value)

const titles: Partial<Record<JobKind, string>> = {
  [JobKind.MAINTAIN]: 'admin.maintain',
  [JobKind.ROTATE_KEYS]: 'admin.rotate',
  [JobKind.RESTORE]: 'admin.restore',
}
const state = (j: Job) => (j.error ? t('admin.job_failed', errorText(j.error)) : t(j.ended ? 'admin.job_done' : 'admin.job_running'))

async function start(kind: JobKind) {
  await action.run(() => withPassword(() => guarded(admin.startJob({ kind }))))
  await load()
}
async function rotate() {
  if (confirm(t('admin.rotate_confirm'))) await start(JobKind.ROTATE_KEYS)
}

const audit = ref(false)
async function download(withAudit: boolean) {
  const file = await withPassword(() => guarded(post(withAudit ? 'backup?audit=1' : 'backup')))
  const link = document.createElement('a')
  link.href = URL.createObjectURL(await file.blob())
  link.download = `keymaster-backup-${new Date().toISOString().replace(/[-:]|\.\d+/g, '')}.json.zst`
  link.click()
  // the download has started by then
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
}

interface Contents {
  created: string
  keys: number
  accounts: number
  rules: number
  tags: number
  audit: boolean
  auditEntries: number
  /** The server makes a backup before it restores one. */
  saves: boolean
}
const file = ref<File>()
const contents = ref<Contents>()
const typed = ref('')
async function choose(event: Event) {
  const chosen = (event.target as HTMLInputElement).files?.[0]
  file.value = contents.value = undefined
  typed.value = ''
  if (!chosen) return
  await action.run(async () => {
    const found = (await (await withPassword(() => guarded(post('restore/check', chosen)))).json()) as Contents
    file.value = chosen
    contents.value = found
  })
}
async function restore() {
  const [chosen, found] = [file.value, contents.value]
  if (!chosen || !found) return
  const worked = await action.run(async () => {
    if (!found.saves) await download(true)
    await messageOf(JobSchema, await withPassword(() => guarded(post('restore', chosen))))
  })
  if (worked) file.value = contents.value = undefined
  await load()
}
</script>

<template>
  <h1>{{ t('admin.maintenance') }}</h1>
  <ErrorNote :text="error" />
  <ErrorNote :text="action.error.value" />

  <section v-if="job" role="status">
    <h2>{{ t(titles[job.kind] ?? '') }}: {{ state(job) }}</h2>
    <p>{{ t('admin.job_started', job.user, job.started ? formatTime(timestampDate(job.started)) : '') }}</p>
    <template v-if="job.total">
      <progress :value="Number(job.done)" :max="Number(job.total)"></progress>
      {{ t('admin.job_progress', job.done, job.total, job.failures.length) }}
      <ul>
        <li v-for="f in job.failures" :key="f.account">{{ f.account }}: {{ f.error ? errorText(f.error) : '' }}</li>
      </ul>
    </template>
    <p v-if="job.saved">{{ t('admin.job_saved', job.saved) }}</p>
    <button v-if="running" type="button" @click="admin.cancelJob({ id: job.id })">{{ t('crud.btn_cancel') }}</button>
  </section>

  <h2>{{ t('admin.backup') }}</h2>
  <p>{{ t('admin.backup_hint') }}</p>
  <p><input id="audit" v-model="audit" type="checkbox" /> <label class="inline" for="audit">{{ t('admin.backup_audit') }}</label></p>
  <button type="button" :disabled="busy" @click="action.run(() => download(audit))">{{ t('admin.backup') }}</button>

  <h2>{{ t('admin.schedule') }}</h2>
  <p v-if="data?.status.backups">
    {{ t('admin.schedule_on', data.status.backups.folder, data.status.backups.last ? formatTime(timestampDate(data.status.backups.last)) : t('devices.never'), data.status.backups.next ? formatTime(timestampDate(data.status.backups.next)) : '') }}
  </p>
  <p v-else-if="data">{{ t('admin.schedule_off') }}</p>

  <h2>{{ t('admin.restore') }}</h2>
  <label>{{ t('admin.restore_file') }} <input type="file" accept=".zst" :disabled="busy" @change="choose" /></label>
  <form v-if="contents && data" @submit.prevent="restore">
    <p>{{ t('admin.restore_holds', formatTime(new Date(contents.created)), contents.keys, contents.accounts, contents.rules, contents.tags) }}</p>
    <p v-if="contents.audit">{{ t('admin.restore_audit', contents.auditEntries) }}</p>
    <p><strong>{{ t('admin.restore_warning') }}</strong> {{ t(contents.saves ? 'admin.restore_saves' : 'admin.restore_downloads') }}</p>
    <label>{{ t('admin.restore_type', data.status.name) }} <input v-model="typed" autocomplete="off" required /></label>
    <button :disabled="busy || typed !== data.status.name">{{ t('admin.restore') }}</button>
  </form>

  <h2>{{ t('admin.rotate') }}</h2>
  <p>{{ t('admin.rotate_hint') }}</p>
  <button type="button" :disabled="busy" @click="rotate">{{ t('admin.rotate') }}</button>

  <h2>{{ t('admin.maintain') }}</h2>
  <p>{{ t('admin.maintain_hint') }}</p>
  <button type="button" :disabled="busy" @click="start(JobKind.MAINTAIN)">{{ t('admin.maintain') }}</button>
</template>
