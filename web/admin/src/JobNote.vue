<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// How the job of the server goes.
import { errorText, formatTime, type Job, JobKind, t, timestampDate } from '@keymaster/shared'
import { admin } from './api'

defineProps<{ job: Job }>()

const titles: Partial<Record<JobKind, string>> = {
  [JobKind.MAINTAIN]: 'admin.maintain',
  [JobKind.ROTATE_KEYS]: 'admin.rotate',
  [JobKind.RESTORE]: 'admin.restore',
  [JobKind.MOVE]: 'admin.database_move',
}
const state = (j: Job) => (j.error ? t('admin.job_failed', errorText(j.error)) : t(j.ended ? 'admin.job_done' : 'admin.job_running'))
</script>

<template>
  <section role="status">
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
    <p v-if="job.kind === JobKind.MOVE && job.ended && !job.error">
      <strong>{{ t('admin.database_moved') }}</strong>
    </p>
    <button v-if="!job.ended" type="button" @click="admin.cancelJob({ id: job.id })">{{ t('crud.btn_cancel') }}</button>
  </section>
</template>
