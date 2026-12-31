<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Finds pages, things to do, clients, sessions, settings and what happened.
import { type AuditLog, formatTime, type Session, type Setting, t, timestampDate } from '@keymaster/shared'
import { computed, nextTick, onMounted, onUnmounted, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { actionName, listActivity } from './activity'
import { admin, guarded } from './api'
import { type Client, listClients } from './clients'
import Icon from './Icon.vue'
import { find, type Target, targets } from './targets'

const emit = defineEmits<{ close: [] }>()
const router = useRouter()
const dialog = useTemplateRef('dialog')
const list = useTemplateRef('list')
const query = ref('')

const clients = shallowRef<Client[]>([])
const sessions = shallowRef<Session[]>([])
const settings = shallowRef<Setting[]>([])
const failed = ref(false)
const miss = () => (failed.value = true)
onMounted(() => {
  dialog.value?.showModal()
  // each by itself, so that one that fails does not hide the others
  listClients().then((c) => {
    clients.value = c
    sessions.value = c.flatMap((x) => x.sessions)
  }, miss)
  guarded(admin.listSettings({})).then((s) => (settings.value = s.settings), miss)
})

// the activity is on the server, so it follows a moment later
const entries = shallowRef<AuditLog[]>([])
const asking = ref(false)
let asked = 0
let timer: ReturnType<typeof setTimeout> | undefined
watch(query, (q) => {
  clearTimeout(timer)
  const mine = ++asked
  entries.value = []
  asking.value = q.trim().length > 1
  if (!asking.value) return
  timer = setTimeout(async () => {
    try {
      const found = await listActivity({ query: q, all: true, limit: 4 })
      if (mine === asked) entries.value = found.entries
    } catch {
      if (mine === asked) miss()
    } finally {
      if (mine === asked) asking.value = false
    }
  }, 250)
})
onUnmounted(() => {
  asked++
  clearTimeout(timer)
})

const known = computed(() => targets(clients.value, sessions.value, settings.value))
const found = computed<Target[]>(() => {
  const q = query.value.trim()
  const direct = find(known.value, q)
  if (!q) return direct
  const search = `?q=${encodeURIComponent(q)}`
  const happened = entries.value.map((e): Target => ({
    group: 'admin.activity',
    title: actionName(e),
    hint: [e.timestamp && formatTime(timestampDate(e.timestamp)), ...e.details.slice(0, 3).map((d) => d.value)].filter(Boolean).join(' · '),
    icon: 'activity',
    to: `/activity${search}&all=1`,
  }))
  return [
    ...direct,
    ...happened,
    { group: 'admin.find_further', title: t('admin.find_in_activity', q), icon: 'activity', to: `/activity${search}&all=1` },
    { group: 'admin.find_further', title: t('admin.find_in_logs', q), icon: 'logs', to: `/logs${search}` },
  ]
})
const groups = computed(() => {
  const all = found.value.map((target, index) => ({ target, index }))
  return [...new Set(found.value.map((x) => x.group))].map((name) => ({ name, items: all.filter((x) => x.target.group === name) }))
})

const at = ref(0)
watch(query, () => (at.value = 0))
async function move(by: number) {
  const n = found.value.length
  if (!n) return
  at.value = (at.value + by + n) % n
  await nextTick()
  list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' })
}
async function open(target?: Target) {
  if (!target) return
  dialog.value?.close()
  await router.push(target.to)
}
</script>

<template>
  <dialog ref="dialog" :aria-label="t('admin.find')" @close="emit('close')" @click.self="dialog?.close()">
    <div class="field">
      <Icon name="search" />
      <input
        v-model="query"
        type="text"
        role="combobox"
        aria-expanded="true"
        aria-controls="found"
        aria-autocomplete="list"
        :aria-activedescendant="found.length ? `found-${at}` : undefined"
        :aria-label="t('admin.find')"
        :placeholder="t('admin.find_hint')"
        spellcheck="false"
        autocomplete="off"
        autofocus
        @keydown.down.prevent="move(1)"
        @keydown.up.prevent="move(-1)"
        @keydown.enter.prevent="open(found[at])"
      />
      <button type="button" class="quiet" :aria-label="t('crud.close')" @click="dialog?.close()"><kbd>Esc</kbd><Icon name="x" /></button>
    </div>
    <div id="found" ref="list" role="listbox" :aria-label="t('admin.find_results')" :aria-busy="asking">
      <div v-for="(g, i) in groups" :key="g.name" role="group" :aria-labelledby="`found-group-${i}`">
        <p :id="`found-group-${i}`">{{ t(g.name) }}</p>
        <div
          v-for="{ target, index } in g.items"
          :id="`found-${index}`"
          :key="index"
          class="item"
          role="option"
          :aria-selected="index === at"
          @mousemove="at = index"
          @click="open(target)"
        >
          <Icon :name="target.icon" />
          <span class="name">{{ target.title }}</span>
          <span v-if="target.hint" class="hint">{{ target.hint }}</span>
        </div>
      </div>
    </div>
    <p v-if="failed" class="failed" role="status">{{ t('admin.find_failed') }}</p>
  </dialog>
</template>

<style scoped>
dialog {
  width: 640px;
  margin-top: 12vh;
  padding: 0;
  overflow: hidden;
}
.field {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 16px;
  border-bottom: 1px solid var(--line);
}
.field .icon {
  color: var(--muted);
}
.field button {
  padding: 0 4px;
}
.field button .icon {
  display: none;
}
.field input,
.field input:focus {
  flex: 1;
  height: 52px;
  padding: 0;
  border: 0;
  background: none;
  font-size: 16px;
  box-shadow: none;
}
#found {
  max-height: min(56vh, 480px);
  padding: 8px;
  overflow-y: auto;
}
#found p {
  padding: 8px 10px 4px;
  font-size: 12.5px;
}
.item {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 38px;
  padding: 4px 10px;
  border-radius: 8px;
  cursor: pointer;
}
.item[aria-selected='true'] {
  background: var(--selected);
}
.item .icon {
  color: var(--muted);
}
.item[aria-selected='true'] .icon {
  color: var(--accent);
}
.name {
  overflow-wrap: anywhere;
}
.hint {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--muted);
  font-size: 13px;
  text-align: right;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.failed {
  padding: 10px 16px;
  border-top: 1px solid var(--line);
  font-size: 13px;
}
@media (max-width: 560px) {
  dialog {
    margin-top: 16px;
  }
  .item {
    min-height: 44px;
  }
  .field kbd {
    display: none;
  }
  .field button .icon {
    display: block;
  }
}
</style>
