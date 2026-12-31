<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// What a rollback changes, or what it leaves as it is.
import { type AuditChange, RecordKind, t } from '@keymaster/shared'
import { computed } from 'vue'
import { perRecord, type RecordChange } from './changes'
import Icon, { type IconName } from './Icon.vue'

const props = defineProps<{ changes: AuditChange[]; stays?: boolean }>()
const records = computed(() => perRecord(props.changes))

const kinds: Partial<Record<RecordKind, [string, IconName]>> = {
  [RecordKind.PUBLIC_KEY]: ['public_key.entity_singular', 'key'],
  [RecordKind.ACCOUNT]: ['account.entity_singular', 'clients'],
  [RecordKind.TAG]: ['tags.entity_singular', 'tag'],
  [RecordKind.RULE]: ['rules.entity_singular', 'rule'],
  [RecordKind.DEVICE]: ['admin.client', 'clients'],
}
const label = (r: RecordChange) => `${t(kinds[r.kind]?.[0] ?? '')} ${r.name || `#${r.id}`}`
function field(c: AuditChange): string {
  // without a field it is about the record itself
  if (!c.field) return t('admin.undo_whole')
  if (c.secret) return `${c.field}: ${t('admin.secret_changed')}`
  return `${c.field}: ${props.stays ? c.after || '–' : `${c.before || '–'} → ${c.after || '–'}`}`
}
</script>

<template>
  <ul>
    <li v-for="(r, i) in records" :key="i">
      <Icon :name="kinds[r.kind]?.[1] ?? 'activity'" />
      <b>{{ label(r) }}</b>
      <span v-if="!stays && r.what === 'gone'">{{ t('admin.undo_gone') }}</span>
      <span v-else-if="!stays && r.what === 'back'">{{ t('admin.undo_back') }}</span>
      <template v-else>
        <span v-for="c in r.fields" :key="c.field">{{ field(c) }}</span>
      </template>
    </li>
  </ul>
</template>

<style scoped>
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 10px;
  padding: 5px 0;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.icon {
  width: 16px;
  height: 16px;
  color: var(--muted);
}
b {
  font-weight: 600;
}
span {
  color: var(--muted);
}
</style>
