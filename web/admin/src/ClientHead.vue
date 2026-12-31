<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// A client at a glance: its name, state, and when it was seen.
import { formatTime, t, timestampDate } from '@keymaster/shared'
import { computed } from 'vue'
import { type Client, unusedFor } from './clients'
import Icon from './Icon.vue'

const props = defineProps<{ client: Client }>()

const state = computed<[string, string] | undefined>(() => {
  const { device, sessions } = props.client
  if (device.removed) return ['', t('admin.client_removed')]
  if (device.locked) return ['bad', t('admin.client_locked')]
  if (sessions.length) return ['good', t('admin.client_connected')]
  const days = unusedFor(props.client, new Date())
  return days ? ['warn', t('admin.client_unused', days)] : undefined
})
const seen = computed(() => {
  const { device, sessions } = props.client
  if (sessions[0]) return t('admin.client_from', sessions[0].address)
  return device.lastSeen ? t('admin.client_seen', formatTime(timestampDate(device.lastSeen))) : t('admin.client_never')
})
</script>

<template>
  <span class="tile" :class="{ bad: client.device.locked && !client.device.removed, grey: client.device.removed }">
    <Icon :name="client.device.locked && !client.device.removed ? 'lock' : 'clients'" />
  </span>
  <div>
    <div class="name">
      <slot><b>{{ client.device.name }}</b></slot>
      <span v-if="state" class="badge" :class="state[0]">{{ state[1] }}</span>
    </div>
    <p>{{ seen }}</p>
  </div>
</template>

<style scoped>
div {
  min-width: 0;
}
.name {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 8px;
  overflow-wrap: anywhere;
}
p {
  font-size: 13px;
}
</style>
