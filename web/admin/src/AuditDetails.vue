<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The details and changes of an audit entry. Secrets come without a value.
import { type AuditChange, type AuditLogDetail, t } from '@keymaster/shared'

defineProps<{ details?: AuditLogDetail[]; changes?: AuditChange[] }>()
</script>

<template>
  <span v-for="d in details" :key="d.key" class="detail">{{ d.key }}: {{ d.value }}</span>
  <ul v-if="changes?.length">
    <li v-for="(c, i) in changes" :key="i">
      {{ c.name }} · {{ c.field }}:
      <template v-if="c.secret">{{ t('admin.secret_changed') }}</template>
      <template v-else><del v-if="c.before">{{ c.before }}</del> <ins v-if="c.after">{{ c.after }}</ins></template>
    </li>
  </ul>
</template>
