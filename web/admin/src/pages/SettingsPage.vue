<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The settings the server runs with; they can only be changed there.
import { type Setting, t, useCall } from '@keymaster/shared'
import { admin, guarded } from '../api'
import DataTable from '../DataTable.vue'
import ErrorNote from '../ErrorNote.vue'
import PasskeysPanel from '../PasskeysPanel.vue'
import { useQuery } from '../query'
import SearchField from '../SearchField.vue'
import type { Column } from '../table'

const { data: settings, error, run: load } = useCall(async () => (await guarded(admin.listSettings({}))).settings)
void load()

const query = useQuery()
const columns = (): Column<Setting>[] => [
  { id: 'name', title: t('admin.setting'), value: (s) => s.name },
  { id: 'value', title: t('admin.setting_value'), value: (s) => s.values.join(', ') },
]
</script>

<template>
  <div class="title"><h1>{{ t('menu.settings') }}</h1></div>
  <p class="hint">{{ t('admin.settings_hint') }}</p>
  <ErrorNote :text="error" />
  <template v-if="settings">
    <div class="tools"><SearchField v-model="query" :label="t('admin.settings_find')" /></div>
    <section class="card">
      <DataTable :label="t('menu.settings')" :columns="columns()" :rows="settings" :row-key="(s) => s.name" :query="query" :empty="t('admin.logs_none')">
        <template #name="{ row }"><code>{{ row.name }}</code></template>
        <template #value="{ row }">{{ row.values.join(', ') || '–' }}</template>
      </DataTable>
    </section>
  </template>
  <PasskeysPanel class="plain" />
</template>

<style scoped>
.hint {
  margin: -8px 0 16px;
}
</style>
