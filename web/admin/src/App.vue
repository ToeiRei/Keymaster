<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// The frame around all pages.
import { t } from '@keymaster/shared'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { admin, guarded, loggedIn } from './api'
import Breadcrumbs from './Breadcrumbs.vue'
import Icon from './Icon.vue'
import PasswordPrompt from './PasswordPrompt.vue'
import { menu, router } from './router'
import ProfileMenu from './ProfileMenu.vue'
import SearchDialog from './SearchDialog.vue'

const route = useRoute()
const login = computed(() => route.path === '/login')
const under = (path: string) => (path === '/' ? route.path === '/' : `${route.path}/`.startsWith(`${path}/`))

watch(loggedIn, (yes) => {
  if (!yes) void router.replace('/login')
})

// which server this is, for those who have several
const server = ref('')
const user = ref('')
watch(
  login,
  async (out) => {
    server.value = user.value = ''
    if (out) return
    try {
      const status = await guarded(admin.getStatus({}))
      server.value = status.name
      user.value = status.user
    } catch {
      // the page tells what is wrong
    }
  },
  { immediate: true },
)

// the menu of small screens
const open = ref(false)
watch(() => route.fullPath, () => (open.value = false))

// the search of the whole app: Ctrl K, Cmd K or /
const finding = ref(false)
const mac = /Mac|iPhone|iPad/.test(navigator.userAgent)
function shortcut(event: KeyboardEvent) {
  const typing = event.target instanceof HTMLElement && !!event.target.closest('input, textarea, select')
  const asked = event.key.toLowerCase() === 'k' ? (mac ? event.metaKey : event.ctrlKey) : event.key === '/' && !typing
  if (!asked || login.value || document.querySelector('dialog[open]')) return
  event.preventDefault()
  finding.value = true
}
onMounted(() => addEventListener('keydown', shortcut))
onUnmounted(() => removeEventListener('keydown', shortcut))

async function logout() {
  try {
    await admin.logout({})
  } finally {
    loggedIn.value = false
  }
}
</script>

<template>
  <main v-if="login" class="login plain"><RouterView /></main>
  <div v-else class="frame" :class="{ 'menu-open': open }" @keydown.esc="open = false">
    <aside>
      <div class="brand">
        <svg viewBox="17 6 66 82" aria-hidden="true">
          <path class="arm" d="M74.5 43L54.5 62L74.5 81" />
          <path class="stem" d="M36.5 42a12 12 0 1 0 0-24 12 12 0 0 0 0 24V81" />
        </svg>
        <div>
          <b>Keymaster</b>
          <small v-if="server">{{ t('admin.server_name', server) }}</small>
        </div>
      </div>
      <nav :aria-label="t('admin.menu')">
        <template v-for="group in menu" :key="group.title">
          <p v-if="group.title">{{ t(group.title) }}</p>
          <RouterLink v-for="page in group.pages" :key="page.path" :to="page.path" :class="{ on: under(page.path) }" :aria-current="under(page.path) ? 'page' : undefined">
            <Icon :name="page.icon" />{{ t(page.title) }}
          </RouterLink>
        </template>
      </nav>
    </aside>
    <div @click="open = false">
      <div class="topbar">
        <button type="button" class="burger" :aria-label="t('admin.menu')" :aria-expanded="open" @click.stop="open = !open"><Icon name="menu" /></button>
        <Breadcrumbs />
        <button type="button" class="find" :aria-label="t('admin.find')" @click="finding = true">
          <Icon name="search" /><span>{{ t('admin.find') }}</span><kbd>{{ mac ? '⌘ K' : t('admin.find_keys') }}</kbd>
        </button>
        <ProfileMenu :user="user" :server="server" @logout="logout" />
      </div>
      <main :class="{ plain: !route.meta.designed }"><RouterView /></main>
    </div>
  </div>
  <SearchDialog v-if="finding" @close="finding = false" />
  <PasswordPrompt />
</template>
