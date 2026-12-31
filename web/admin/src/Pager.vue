<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Moves through the pages of a table.
import { t } from '@keymaster/shared'
import { computed } from 'vue'
import Icon from './Icon.vue'
import { pageSize, pageSizes } from './table'

const props = defineProps<{
  /** How many rows there are, if that is known. */
  total?: number
  /** Whether there is a next page, if it is not. */
  more?: boolean
  busy?: boolean
}>()
/** The page shown, from 0 on. */
const page = defineModel<number>({ required: true })

const pages = computed(() => (props.total === undefined ? page.value + (props.more ? 2 : 1) : Math.max(1, Math.ceil(props.total / pageSize.value))))
// the first, the last, and those around the current one; 0 stands for a gap
const numbers = computed(() => {
  if (props.total === undefined) return []
  const near = Array.from({ length: pages.value }, (_, i) => i + 1).filter((n) => n === 1 || n === pages.value || Math.abs(n - page.value - 1) <= 1)
  return near.flatMap((n, i) => (i && n - (near[i - 1] ?? 0) > 1 ? [0, n] : [n]))
})
const where = computed(() =>
  props.total === undefined
    ? t('admin.page_number', page.value + 1)
    : t('admin.page_rows', props.total ? page.value * pageSize.value + 1 : 0, Math.min(props.total, (page.value + 1) * pageSize.value), props.total),
)
</script>

<template>
  <div v-if="pages > 1 || (total ?? pageSizes.length) > (pageSizes[0] ?? 0) || page > 0" class="pager">
    <p role="status">{{ where }}</p>
    <label class="inline">
      {{ t('admin.page_size') }}
      <select v-model.number="pageSize">
        <option v-for="n in pageSizes" :key="n" :value="n">{{ n }}</option>
      </select>
    </label>
    <nav v-if="pages > 1" :aria-label="t('admin.pages')">
      <button type="button" class="turn back" :aria-label="t('admin.page_previous')" :disabled="page === 0 || busy" @click="page--"><Icon name="arrow" /></button>
      <template v-for="(n, i) in numbers" :key="i">
        <button v-if="n" type="button" class="quiet" :aria-label="t('admin.page_number', n)" :aria-current="n === page + 1 ? 'page' : undefined" @click="page = n - 1">{{ n }}</button>
        <span v-else>…</span>
      </template>
      <button type="button" class="turn" :aria-label="t('admin.page_next')" :disabled="page + 1 >= pages || busy" @click="page++"><Icon name="arrow" /></button>
    </nav>
  </div>
</template>

<style scoped>
.pager {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
  padding: 10px 16px;
  border-top: 1px solid var(--line);
  font-size: 13px;
}
.pager p {
  margin-right: auto;
}
label {
  color: var(--muted);
}
select {
  width: auto;
  height: 32px;
}
nav {
  display: flex;
  align-items: center;
  gap: 4px;
}
nav button {
  min-width: 32px;
  padding: 0 8px;
}
nav button[aria-current] {
  background: var(--selected);
  color: var(--accent);
}
nav span {
  color: var(--muted);
}
.back .icon {
  transform: scaleX(-1);
}
</style>
