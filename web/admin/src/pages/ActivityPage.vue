<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The audit entries about clients and the server, or all of them.
import { t } from '@keymaster/shared'
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AuditTable from '../AuditTable.vue'
import { useQuery } from '../query'
import SearchField from '../SearchField.vue'

const query = useQuery()
const route = useRoute()
const router = useRouter()
const all = computed({
  get: () => route.query.all === '1',
  set: (yes) => void router.replace({ query: { ...route.query, all: yes ? '1' : undefined } }),
})
</script>

<template>
  <div class="title"><h1>{{ t('admin.activity') }}</h1></div>
  <div class="tools">
    <SearchField v-model="query" :label="t('admin.activity_find')" />
    <div class="segments" role="group" :aria-label="t('admin.activity_which')">
      <button type="button" :aria-pressed="!all" @click="all = false">{{ t('admin.activity_server') }}</button>
      <button type="button" :aria-pressed="all" @click="all = true">{{ t('admin.activity_all') }}</button>
    </div>
  </div>
  <section class="card"><AuditTable :query="query" :all="all" /></section>
</template>
