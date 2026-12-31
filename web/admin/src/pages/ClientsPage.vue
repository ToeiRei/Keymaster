<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Who changes how much, and each client with what can be done about it.
import { dayName, formatTime, t, timestampDate, useCall } from '@keymaster/shared'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { admin, guarded } from '../api'
import ClientDetails from '../ClientDetails.vue'
import ClientHead from '../ClientHead.vue'
import { activityOf, type Client, type Days, listClients, range, sumOf, unusedFor, withRemoved } from '../clients'
import ErrorNote from '../ErrorNote.vue'
import Icon from '../Icon.vue'
import { matches, termsOf } from '../match'
import Pager from '../Pager.vue'
import PairDialog from '../PairDialog.vue'
import { byItself, useRefresh } from '../refresh'
import RemoveDialog from '../RemoveDialog.vue'
import SearchField from '../SearchField.vue'
import { pageSize } from '../table'
import YearChart from '../YearChart.vue'

const props = defineProps<{ id?: string }>()
const router = useRouter()

// what they did takes a call for each, so it is asked for once a minute
const activity = ref(new Map<bigint, { days: Days; kept: string }>())
let asked = 0
const today = ref(new Date())
const { data: clients, error, run: load } = useCall(async (options?: typeof byItself) => {
  const list = await listClients(options)
  if (!options || Date.now() - asked >= 60_000 || list.some((c) => !activity.value.has(c.device.id))) {
    asked = Date.now()
    activity.value = new Map(await Promise.all(list.map(async (c) => [c.device.id, await activityOf(c.device.id, options)] as const)))
    today.value = new Date()
  }
  return list
})
useRefresh(load)

const open = computed(() => clients.value?.find((c) => String(c.device.id) === props.id))
const query = ref('')
const wordsOf = ({ device, sessions }: Client) =>
  [device.name, device.lastAddress, device.fingerprint, device.removed && t('admin.client_removed'), device.locked && t('admin.client_locked'), sessions.length && t('admin.client_connected')].filter(Boolean).join(' ')
const rows = computed(() => {
  const terms = termsOf(query.value)
  const shown = (clients.value ?? [])
    .filter((c) => withRemoved.value || !c.device.removed || c === open.value)
    .filter((c) => matches(terms, wordsOf(c)))
    .map((client) => ({ client, sum: sumOf(activity.value.get(client.device.id)?.days ?? new Map(), today.value, range.value) }))
  const most = Math.max(1, ...shown.map((r) => r.sum))
  return shown.map((r) => ({ ...r, share: r.sum / most, unused: unusedFor(r.client, today.value) > 0 })).sort((a, b) => b.sum - a.sum)
})
const page = ref(0)
watch([query, range, withRemoved, pageSize], () => (page.value = 0))
// a client opened by its address is on its page
watch(
  () => [props.id, rows.value.length] as const,
  ([id], before) => {
    if (id && id === before?.[0]) return
    const index = rows.value.findIndex((r) => r.client === open.value)
    page.value = index >= 0 ? Math.floor(index / pageSize.value) : Math.min(page.value, Math.max(0, Math.ceil(rows.value.length / pageSize.value) - 1))
  },
)
const paged = computed(() => rows.value.slice(page.value * pageSize.value, (page.value + 1) * pageSize.value))
const ranges: [number, string][] = [
  [30, 'admin.range_month'],
  [90, 'admin.range_quarter'],
  [365, 'admin.range_year'],
]
const charted = computed(() =>
  (open.value ? [open.value] : (clients.value ?? [])).map((c) => ({ name: c.device.name, days: activity.value.get(c.device.id)?.days ?? new Map<string, number>() })),
)
// a day of the open client leads to undoing what it changed since
const link = computed(() => {
  const id = open.value?.device.id
  if (id === undefined) return undefined
  const kept = activity.value.get(id)?.kept ?? dayName(today.value)
  return (day: string) => (day >= kept ? `/clients/${id}/undo?since=${day}` : undefined)
})

const show = (id?: bigint) => router.replace(id === undefined ? '/clients' : `/clients/${id}`)

// the search of the app opens the dialog by the address
const route = useRoute()
const pairing = ref(false)
watch(
  () => route.query.pair,
  (pair) => {
    if (!pair) return
    pairing.value = true
    void router.replace({ path: route.path })
  },
  { immediate: true },
)
const change = useCall((call: () => Promise<unknown>) => guarded(call()))
async function lock({ device }: Client) {
  if (await change.run(() => (device.locked ? admin.unlockDevice({ id: device.id }) : admin.lockDevice({ id: device.id })))) await load()
}
const removing = ref<Client>()
async function remove(undo: boolean) {
  const id = removing.value?.device.id
  removing.value = undefined
  if (id === undefined || !(await change.run(() => admin.removeDevice({ id })))) return
  if (undo) await router.push(`/clients/${id}/undo`)
  else {
    await show()
    await load()
  }
}
const paired = (c: Client) => (c.device.added ? formatTime(timestampDate(c.device.added)) : '')
</script>

<template>
  <div class="title">
    <h1>{{ t('admin.clients') }}</h1>
    <button type="button" @click="pairing = true"><Icon name="plus" />{{ t('admin.client_pair') }}</button>
  </div>
  <ErrorNote :text="error" />
  <ErrorNote :text="change.error.value" />

  <section v-if="clients && !clients.length" class="card none">
    <h2>{{ t('admin.clients_none') }}</h2>
    <p>{{ t('admin.clients_none_hint') }}</p>
    <button type="button" class="primary" @click="pairing = true">{{ t('admin.client_pair') }}</button>
  </section>
  <template v-else-if="clients">
    <section class="card">
      <YearChart :clients="charted" :today="today" :link="link">
        <button v-if="open" type="button" @click="show()">{{ t('admin.clients_all') }}</button>
      </YearChart>
    </section>

    <div class="filters">
      <h2>{{ t('admin.clients_most') }}</h2>
      <div class="segments" role="group" :aria-label="t('admin.range')">
        <button v-for="[days, name] in ranges" :key="days" type="button" :aria-pressed="range === days" @click="range = days">{{ t(name) }}</button>
      </div>
      <SearchField v-model="query" :label="t('admin.clients_find')" />
      <label class="inline"><input v-model="withRemoved" type="checkbox" /> {{ t('admin.clients_removed') }}</label>
    </div>

    <section class="card">
      <p v-if="!rows.length" class="empty">{{ t(query ? 'admin.logs_none' : 'admin.clients_only_removed') }}</p>
      <div v-for="{ client, sum, share, unused } in paged" :key="String(client.device.id)" class="client" :class="{ open: client === open }">
        <div class="row">
          <ClientHead :client="client">
            <button type="button" class="name" :aria-expanded="client === open" @click="show(client === open ? undefined : client.device.id)">{{ client.device.name }}</button>
          </ClientHead>
          <span class="much">
            <span class="track"><span :style="{ width: `${share * 100}%` }"></span></span>
            <b :title="t('admin.changes', sum)">{{ sum }}</b>
          </span>
          <button v-if="unused && client !== open" type="button" class="warns" @click="removing = client">{{ t('admin.remove') }}</button>
          <span v-else class="arrow"><Icon name="arrow" /></span>
        </div>
        <ClientDetails v-if="client === open" :key="`${client.device.id} ${sum}`" :client="client" :paired="paired(client)" @lock="lock(client)" @remove="removing = client" />
      </div>
      <Pager v-model="page" :total="rows.length" />
    </section>
  </template>

  <PairDialog v-if="pairing" @paired="load()" @close="pairing = false" />
  <RemoveDialog v-if="removing" :name="removing.device.name" @remove="remove" @close="removing = undefined" />
</template>

<style scoped>
.none {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 48px 24px;
  text-align: center;
}
.none button {
  margin-top: 12px;
}
.empty {
  padding: 20px 16px;
}
.filters {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-bottom: 12px;
}
.filters h2 {
  font-size: 14px;
}
.filters label {
  margin-left: auto;
}
.client + .client {
  border-top: 1px solid var(--line);
}
.row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 64px;
  padding: 12px 16px;
}
.row > :deep(div) {
  flex: 1;
}
.row:hover,
.open > .row {
  background: var(--hover);
}
/* the whole line opens the client */
.name {
  height: auto;
  min-height: 0;
  padding: 0;
  border: 0;
  background: none;
  font-size: inherit;
  white-space: normal;
  text-align: start;
  box-shadow: none;
}
.name:hover {
  background: none;
}
.name::after {
  position: absolute;
  inset: 0;
  content: '';
}
.name:focus-visible {
  outline: 0;
}
.name:focus-visible::after {
  border-radius: 8px;
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.much {
  display: flex;
  flex: none;
  align-items: center;
  gap: 12px;
  width: 38%;
}
.much b {
  width: 40px;
  font-variant-numeric: tabular-nums;
  text-align: right;
}
.track {
  flex: 1;
  height: 10px;
  border-radius: 5px;
  background: var(--soft);
}
.track span {
  display: block;
  height: 100%;
  border-radius: 5px;
  background: var(--mark);
  transition: width 0.24s ease-out;
}
.warns,
.arrow {
  position: relative;
  flex: none;
  min-width: 96px;
}
.arrow {
  display: flex;
  justify-content: flex-end;
  color: var(--muted);
  pointer-events: none;
}
.arrow .icon {
  width: 16px;
  height: 16px;
  transition: transform 0.2s ease-out;
}
.open .arrow .icon {
  transform: rotate(90deg);
}
@media (max-width: 860px) {
  .row {
    flex-wrap: wrap;
  }
  .much {
    order: 3;
    width: 100%;
  }
  .arrow {
    min-width: 0;
  }
}
</style>
