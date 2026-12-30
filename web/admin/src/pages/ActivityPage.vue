<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The audit entries about devices and the server.
import { t } from '@keymaster/shared'
import AuditTable from '../AuditTable.vue'
</script>

<template>
  <h1>{{ t('admin.activity') }}</h1>
  <AuditTable />
</template>
