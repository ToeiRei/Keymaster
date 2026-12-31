<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts" generic="T">
// A table with sorting, searching and pages. A cell shows the value of its
// column, or the slot with the id of the column.
import { formatTime } from '@keymaster/shared'
import { computed, ref, watch } from 'vue'
import Icon from './Icon.vue'
import { matches, termsOf } from './match'
import Pager from './Pager.vue'
import { type Column, compare, pageSize } from './table'

const props = defineProps<{
  label: string
  columns: Column<T>[]
  rows: readonly T[]
  rowKey: (row: T) => string
  /** What the rows have to match. */
  query?: string
  /** What to say if there are no rows. */
  empty: string
  /** Whether the rows are a page already, in the order of the server. */
  fixed?: boolean
}>()
defineSlots<Record<string, (props: { row: T }) => unknown>>()

const sort = ref<{ id: string; down: boolean }>()
function sortBy(id: string) {
  // up, down, and back to how it was
  sort.value = sort.value?.id !== id ? { id, down: false } : sort.value.down ? undefined : { id, down: true }
}
const order = (id: string) => (sort.value?.id !== id ? undefined : sort.value.down ? 'descending' : 'ascending')

const text = (row: T, column: Column<T>) => {
  const value = column.value?.(row)
  return value instanceof Date ? formatTime(value) : String(value ?? '')
}
const found = computed(() => {
  if (props.fixed) return props.rows
  const terms = termsOf(props.query ?? '')
  const rows = terms.length ? props.rows.filter((row) => matches(terms, props.columns.map((c) => text(row, c)).join(' '))) : [...props.rows]
  const by = props.columns.find((c) => c.id === sort.value?.id)?.value
  if (!by) return rows
  const direction = sort.value?.down ? -1 : 1
  return rows.sort((a, b) => direction * compare(by(a), by(b)))
})

const page = ref(0)
watch([() => props.query, sort, pageSize], () => (page.value = 0))
// rows can go away while the last page is open
watch(
  () => found.value.length,
  (n) => (page.value = Math.min(page.value, Math.max(0, Math.ceil(n / pageSize.value) - 1))),
)
const shown = computed(() => (props.fixed ? found.value : found.value.slice(page.value * pageSize.value, (page.value + 1) * pageSize.value)))
</script>

<template>
  <div>
    <div class="scroll">
      <table :aria-label="label">
        <thead>
          <tr>
            <th v-for="c in columns" :key="c.id" scope="col" :aria-sort="order(c.id)">
              <button v-if="c.value && !fixed" type="button" :class="order(c.id)" @click="sortBy(c.id)">{{ c.title }}<Icon :name="order(c.id) === 'ascending' ? 'up' : order(c.id) === 'descending' ? 'down' : 'sort'" /></button>
              <template v-else>{{ c.title }}</template>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in shown" :key="rowKey(row)">
            <td v-for="c in columns" :key="c.id">
              <slot :name="c.id" :row="row">{{ text(row, c) }}</slot>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!shown.length" class="empty">{{ empty }}</p>
    <Pager v-if="!fixed" v-model="page" :total="found.length" />
  </div>
</template>

<style scoped>
.scroll {
  overflow-x: auto;
}
th,
td {
  padding: 10px 16px;
}
th {
  height: 40px;
  padding-block: 0;
  background: var(--soft);
  vertical-align: middle;
  white-space: nowrap;
}
tbody tr:last-child td {
  border-bottom: 0;
}
tbody tr:hover {
  background: var(--hover);
}
th button {
  gap: 4px;
  height: 28px;
  min-height: 0;
  margin-left: -8px;
  padding: 0 8px;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  box-shadow: none;
}
th button:hover,
th .ascending,
th .descending {
  color: var(--text);
}
th .icon {
  width: 14px;
  height: 14px;
  opacity: 0.45;
}
th .ascending .icon,
th .descending .icon {
  opacity: 1;
  color: var(--accent);
}
.empty {
  padding: 24px 16px;
  text-align: center;
}
</style>
