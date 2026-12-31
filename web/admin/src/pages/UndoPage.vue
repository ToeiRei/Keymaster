<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Undoing what a client changed: pick a day, see what happens, do it.
import { type AuditLog, dayName, dayOf, formatDay, formatTime, t, timestampDate, tn, useCall } from '@keymaster/shared'
import { computed, nextTick, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { actionName } from '../activity'
import { admin, guarded } from '../api'
import AuditDetails from '../AuditDetails.vue'
import ChangeList from '../ChangeList.vue'
import { perRecord } from '../changes'
import ClientHead from '../ClientHead.vue'
import { activityOf, listClients } from '../clients'
import DayPicker from '../DayPicker.vue'
import ErrorNote from '../ErrorNote.vue'
import Icon from '../Icon.vue'
import { byItself, useRefresh } from '../refresh'
import { useRollback } from '../rollback'

const props = defineProps<{ id: string; day?: unknown }>()
const router = useRouter()
const id = computed(() => BigInt(props.id))

const today = ref(new Date())
const { data: loaded, error, run: load } = useCall(async (options?: typeof byItself) => {
  const asked = id.value
  const [clients, activity] = await Promise.all([listClients(options), activityOf(asked, options)])
  today.value = new Date()
  return { id: asked, client: clients.find((c) => c.device.id === asked), ...activity }
})
useRefresh(load)
// never show one client while undoing another
const data = computed(() => (loaded.value?.id === id.value ? loaded.value : undefined))
watch(id, () => void load())

// the picked day is in the address, for reloading and going back
const day = computed({
  get: () => {
    const name = typeof props.day === 'string' ? props.day : ''
    return data.value && dayOf(name) && name >= data.value.kept && name <= dayName(today.value) ? name : undefined
  },
  set: (since) => void router.replace({ query: { since } }),
})
const since = computed(() => (day.value ? dayOf(day.value) : undefined))
const { preview, done, error: failed, running, show, undo } = useRollback(
  { previewRollback: (r) => guarded(admin.previewRollback(r)), rollbackDevice: (r) => guarded(admin.rollbackDevice(r)) },
  id,
  since,
)
watch([id, since], () => void show(), { immediate: true })

const result = computed(() => done.value ?? preview.value)
const count = computed(() => perRecord(result.value?.undone ?? []).length)
const stays = computed(() => perRecord(result.value?.kept ?? []).length)
const detail = (e: AuditLog, key: string) => e.details.find((d) => d.key === key)?.value ?? ''
const isLost = (e: AuditLog) => e.action === 'account.decommission' && detail(e, 'result') !== 'error'
const lost = computed(() => result.value?.onHosts.filter(isLost) ?? [])
const onHosts = computed(() => result.value?.onHosts.filter((e) => !isLost(e)) ?? [])
// what the button does not do, beside it, as the list can be long
const leaves = computed(() =>
  [stays.value && tn('admin.undo_stays', stays.value), onHosts.value.length && tn('admin.undo_check', onHosts.value.length), lost.value.length && tn('admin.undo_lost', lost.value.length)]
    .filter(Boolean)
    .join(', '),
)

const undoing = ref(false)
const heading = useTemplateRef('heading')
const finished = useTemplateRef('finished')
onMounted(() => heading.value?.focus())
async function start() {
  undoing.value = true
  await undo()
  undoing.value = false
  if (!done.value) return
  await nextTick()
  finished.value?.focus()
  await load()
}

const change = useCall(() => guarded(admin.lockDevice({ id: id.value })))
async function lock() {
  if (await change.run()) await load()
}
</script>

<template>
  <div class="title">
    <h1 ref="heading" tabindex="-1">{{ t('admin.undo_title', data?.client?.device.name ?? '…') }}</h1>
  </div>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />
  <p v-if="data && !data.client">{{ t('admin.client_unknown') }}</p>

  <section v-if="data?.client" class="card">
    <div class="who"><ClientHead :client="data.client" /></div>
    <div v-if="data.client.sessions.length && !data.client.device.locked && !done" class="note warn">
      <Icon name="alert" />
      <p>{{ t('admin.undo_connected', data.client.device.name) }}</p>
      <button type="button" :disabled="change.running.value" @click="lock"><Icon name="lock" />{{ t('devices.lock') }}</button>
    </div>

    <div v-if="done" class="done" role="status">
      <span class="mark"><Icon name="ok" /></span>
      <h2 ref="finished" tabindex="-1">{{ tn('admin.undo_done', count) }}</h2>
      <p>{{ done.accounts.length ? `${tn('admin.undo_deploy', done.accounts.length)} ${t('admin.undo_deploy_how')}` : t('admin.undo_no_deploy') }}</p>
    </div>

    <div class="undo" :class="{ single: done }">
      <div v-if="!done" class="pick">
        <DayPicker v-model="day" :days="data.days" :first="data.kept" :today="today" :disabled="undoing" />
        <p class="small">{{ t('admin.undo_kept', formatDay(dayOf(data.kept) ?? today)) }}</p>
      </div>
      <div class="what" :aria-busy="running">
        <div v-if="!since && !done" class="ask">
          <Icon name="undo" />
          <h2>{{ t('admin.undo_which') }}</h2>
          <p>{{ t('admin.undo_which_hint') }}</p>
        </div>
        <template v-else>
          <h2 v-if="since && !done">{{ t('admin.undo_since', formatDay(since)) }}</h2>
          <div v-if="failed" class="failed">
            <ErrorNote :text="failed" />
            <button type="button" :disabled="running" @click="show">{{ t('admin.undo_again') }}</button>
          </div>
          <p v-if="running && !result">{{ t('admin.undo_loading') }}</p>
          <template v-if="result">
            <div v-if="lost.length" class="lost">
              <Icon name="alert" />
              <div>
                <b>{{ tn('admin.undo_lost', lost.length) }}</b>
                <p>{{ t('admin.undo_lost_hint') }}</p>
                <ul>
                  <li v-for="e in lost" :key="String(e.id)">{{ detail(e, 'connection') }}</li>
                </ul>
              </div>
            </div>
            <template v-if="count && !done">
              <h3>{{ t('admin.undo_will') }} <span class="number">{{ count }}</span></h3>
              <ChangeList :changes="result.undone" />
            </template>
            <template v-if="stays">
              <h3>{{ t('admin.undo_keeps') }} <span class="number">{{ stays }}</span> <small>{{ t('admin.undo_keeps_hint') }}</small></h3>
              <ChangeList :changes="result.kept" stays />
            </template>
            <template v-if="onHosts.length">
              <h3>{{ t('admin.undo_look') }} <span class="number">{{ onHosts.length }}</span> <small>{{ t('admin.undo_look_hint') }}</small></h3>
              <ul class="entries">
                <li v-for="e in onHosts" :key="String(e.id)">
                  <b>{{ actionName(e) }}</b>
                  <span>{{ e.timestamp ? formatTime(timestampDate(e.timestamp)) : '' }}</span>
                  <span><AuditDetails :details="e.details" /></span>
                </li>
              </ul>
            </template>
            <p v-if="!count && !done" class="nothing">{{ t('devices.rollback_nothing') }}</p>
          </template>
        </template>
      </div>
    </div>

    <div v-if="done" class="note warn">
      <Icon name="lock" />
      <p>{{ t('admin.undo_password', data.client.device.name) }}</p>
      <RouterLink class="button" to="/#password">{{ t('admin.password_change') }}</RouterLink>
    </div>
    <div v-if="done" class="bar">
      <p>{{ t('admin.undo_logged') }}</p>
      <RouterLink class="button" :to="`/clients/${id}`">{{ t('admin.done') }}</RouterLink>
    </div>
    <div v-else class="bar">
      <p>{{ leaves }}</p>
      <RouterLink class="button" :to="`/clients/${id}`">{{ t('crud.btn_cancel') }}</RouterLink>
      <button type="button" class="danger" :disabled="!preview || !count || running || !!failed" @click="start">
        {{ undoing ? t('admin.undo_running') : preview && count ? tn('admin.undo_button', count) : t('admin.undo') }}
      </button>
    </div>
  </section>
</template>

<style scoped>
.who {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--line);
}
.undo {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
}
.undo.single {
  grid-template-columns: minmax(0, 1fr);
}
.pick {
  min-width: 0;
  padding: 16px;
}
.small {
  margin-top: 12px;
  font-size: 12.5px;
}
.what {
  display: flex;
  flex-direction: column;
  min-height: 300px;
  padding: 16px;
  border-left: 1px solid var(--line);
}
.single .what {
  min-height: 0;
  border-left: 0;
}
.single .what:not(:has(*)) {
  display: none;
}
.what h3 {
  margin-top: 14px;
}
.number {
  margin-left: 4px;
  color: var(--muted);
}
h3 small {
  margin-left: 8px;
  font-size: inherit;
  font-weight: 400;
}
.ask {
  margin: auto;
  text-align: center;
}
.ask .icon {
  width: 28px;
  height: 28px;
  margin-bottom: 8px;
  color: var(--mark);
}
.failed {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin-top: 12px;
}
.nothing {
  margin-top: 8px;
}
.lost {
  display: flex;
  gap: 12px;
  margin-top: 12px;
  padding: 12px;
  border-radius: 10px;
  background: var(--bad-area);
  font-size: 13px;
}
.lost > .icon,
.lost b {
  color: var(--bad);
}
.lost p {
  color: var(--text);
}
.lost ul {
  margin: 6px 0 0;
  padding-left: 18px;
}
.entries {
  margin: 0;
  padding: 0;
  list-style: none;
}
.entries li {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 10px;
  padding: 5px 0;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.entries b {
  font-weight: 600;
}
.entries span {
  color: var(--muted);
}
.done {
  display: grid;
  justify-items: center;
  gap: 6px;
  padding: 36px 16px;
  text-align: center;
}
.done h2:focus {
  outline: 0;
}
.done p {
  max-width: 460px;
}
.mark {
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  margin-bottom: 8px;
  border-radius: 50%;
  background: var(--good-area);
  color: var(--good);
}
/* the buttons stay in sight, however long the list is */
.bar {
  position: sticky;
  bottom: 0;
  background: var(--card);
}
@media (max-width: 860px) {
  .undo {
    grid-template-columns: minmax(0, 1fr);
  }
  .what {
    min-height: 160px;
    border-top: 1px solid var(--line);
    border-left: 0;
  }
}
</style>
