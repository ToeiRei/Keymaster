<!--
  Copyright (c) 2027 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The frame around all pages.
import { language, languages, setLanguage, t } from '@keymaster/shared'
import { watch } from 'vue'
import { useRoute } from 'vue-router'
import { admin, loggedIn } from './api'
import PasswordPrompt from './PasswordPrompt.vue'
import { pages, router } from './router'

const route = useRoute()

watch(loggedIn, (yes) => {
  if (!yes) void router.replace('/login')
})

async function logout() {
  try {
    await admin.logout({})
  } finally {
    loggedIn.value = false
  }
}
</script>

<template>
  <header>
    <strong>Keymaster</strong>
    <nav v-if="route.path !== '/login'">
      <RouterLink v-for="page in pages" :key="page.path" :to="page.path">{{ t(page.title) }}</RouterLink>
    </nav>
    <select :value="language" :aria-label="t('menu.language')" @change="setLanguage(($event.target as HTMLSelectElement).value)">
      <option v-for="(name, code) in languages" :key="code" :value="code">{{ name }}</option>
    </select>
    <button v-if="route.path !== '/login'" type="button" @click="logout">{{ t('admin.logout') }}</button>
  </header>
  <p>{{ t('admin.wip') }}</p>
  <main><RouterView /></main>
  <PasswordPrompt />
</template>
