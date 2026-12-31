<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// What there is to know about the open client, and what can be done.
import { formatTime, t, timestampDate, useCall } from '@keymaster/shared'
import { ref } from 'vue'
import { actionName, listActivity } from './activity'
import AuditDetails from './AuditDetails.vue'
import AuditTable from './AuditTable.vue'
import type { Client } from './clients'
import ErrorNote from './ErrorNote.vue'
import Icon from './Icon.vue'

const props = defineProps<{ client: Client; paired: string }>()
const emit = defineEmits<{ lock: []; remove: [] }>()

const { data: last, error, run } = useCall(() => listActivity({ device: props.client.device.id, limit: 3 }))
void run()
const all = ref(false)
</script>

<template>
  <div class="details">
    <div v-if="client.device.locked && !client.device.removed" class="note bad">
      <Icon name="lock" />
      <p>{{ t('admin.client_locked_hint') }}</p>
    </div>
    <div class="halves">
      <dl>
        <dt>{{ t('admin.address') }}</dt>
        <dd>{{ client.device.lastAddress || '–' }}</dd>
        <dt>{{ t('admin.client_since') }}</dt>
        <dd>{{ paired }}</dd>
        <dt>{{ t('devices.col_fingerprint') }}</dt>
        <dd><code>{{ client.device.fingerprint }}</code></dd>
        <dt>{{ t('admin.public_key') }}</dt>
        <dd><code>{{ client.device.publicKey }}</code></dd>
      </dl>
      <div class="last">
        <h3>{{ t('admin.client_last') }}</h3>
        <ErrorNote :text="error" />
        <p v-if="last && !last.entries.length">{{ t('admin.activity_none') }}</p>
        <ul v-if="last?.entries.length">
          <li v-for="e in last.entries" :key="String(e.id)">
            <b>{{ actionName(e) }}</b>
            <span>{{ e.timestamp ? formatTime(timestampDate(e.timestamp)) : '' }}</span>
            <span><AuditDetails :details="e.details" /></span>
          </li>
        </ul>
        <button v-if="last?.next" type="button" class="quiet" :aria-expanded="all" @click="all = !all">{{ t(all ? 'admin.client_less' : 'admin.client_all') }}</button>
      </div>
    </div>
    <div v-if="all" class="everything"><AuditTable :device="client.device.id" /></div>
    <div class="bar">
      <button v-if="!client.device.removed" type="button" class="warns" @click="emit('remove')">{{ t('admin.remove') }}</button>
      <span v-else></span>
      <RouterLink class="button" :to="`/clients/${client.device.id}/undo`"><Icon name="undo" />{{ t('admin.undo') }}</RouterLink>
      <button v-if="!client.device.removed" type="button" @click="emit('lock')">
        <Icon v-if="!client.device.locked" name="lock" />{{ t(client.device.locked ? 'devices.unlock' : 'devices.lock') }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.details {
  border-top: 1px solid var(--line);
}
.halves {
  display: grid;
  grid-template-columns: 1fr 1fr;
}
dl,
.last {
  align-content: start;
  padding: 14px 16px;
}
.last {
  border-left: 1px solid var(--line);
}
.last h3 {
  margin-bottom: 6px;
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 10px;
  padding: 5px 0;
  font-size: 13px;
  overflow-wrap: anywhere;
}
li b {
  font-weight: 600;
}
li span {
  color: var(--muted);
}
.quiet {
  margin: 4px 0 0 -12px;
  font-size: 13px;
}
.everything {
  border-top: 1px solid var(--line);
}
@media (max-width: 860px) {
  .halves {
    grid-template-columns: minmax(0, 1fr);
  }
  .last {
    border-top: 1px solid var(--line);
    border-left: 0;
  }
}
</style>
