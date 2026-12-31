<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The settings the server runs with; they can only be changed there.
import { t, useCall } from '@keymaster/shared'
import { admin, guarded } from '../api'
import ErrorNote from '../ErrorNote.vue'
import PasskeysPanel from '../PasskeysPanel.vue'

const { data: settings, error, run: load } = useCall(async () => (await guarded(admin.listSettings({}))).settings)
void load()
</script>

<template>
  <h1>{{ t('menu.settings') }}</h1>
  <p>{{ t('admin.settings_hint') }}</p>
  <ErrorNote :text="error" />
  <dl>
    <template v-for="s in settings" :key="s.name">
      <dt><code>{{ s.name }}</code></dt>
      <dd>{{ s.values.length ? s.values.join(', ') : '–' }}</dd>
    </template>
  </dl>
  <PasskeysPanel />
</template>
