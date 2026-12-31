<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Where to type what a list should show.
import { t } from '@keymaster/shared'
import Icon from './Icon.vue'

defineProps<{ label: string }>()
const query = defineModel<string>({ required: true })
</script>

<template>
  <div class="search" role="search">
    <Icon name="search" />
    <input v-model="query" type="search" :placeholder="label" :aria-label="label" spellcheck="false" autocomplete="off" @keydown.esc="query = ''" />
    <button v-if="query" type="button" class="quiet" :aria-label="t('admin.find_clear')" @click="query = ''"><Icon name="x" /></button>
  </div>
</template>

<style scoped>
.search {
  position: relative;
  flex: 0 1 320px;
  min-width: 200px;
}
.search > .icon {
  position: absolute;
  top: 50%;
  left: 11px;
  width: 16px;
  height: 16px;
  translate: 0 -50%;
  color: var(--muted);
  pointer-events: none;
}
.search input {
  height: 32px;
  padding: 0 36px 0 34px;
}
.search input::-webkit-search-cancel-button {
  display: none;
}
.search button {
  position: absolute;
  top: 50%;
  right: 3px;
  width: 26px;
  height: 26px;
  min-height: 0;
  padding: 0;
  translate: 0 -50%;
}
@media (max-width: 860px) {
  .search {
    flex: 1 1 100%;
  }
}
</style>
