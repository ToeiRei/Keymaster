<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Who is logged in, and what is about them: the language, the password, leaving.
import { language, languages, setLanguage, t } from '@keymaster/shared'
import { onMounted, onUnmounted, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import Icon from './Icon.vue'

defineProps<{ user: string; server: string }>()
const emit = defineEmits<{ logout: [] }>()

const open = ref(false)
const box = useTemplateRef('box')
const button = useTemplateRef('button')
const route = useRoute()
watch(
  () => route.fullPath,
  () => (open.value = false),
)
const outside = (event: Event) => {
  if (event.target instanceof Node && !box.value?.contains(event.target)) open.value = false
}
onMounted(() => {
  addEventListener('pointerdown', outside)
  addEventListener('focusin', outside)
})
onUnmounted(() => {
  removeEventListener('pointerdown', outside)
  removeEventListener('focusin', outside)
})
function close() {
  if (!open.value) return
  open.value = false
  button.value?.focus()
}
</script>

<template>
  <div ref="box" class="profile" @keydown.esc="close">
    <button ref="button" type="button" class="quiet" :aria-expanded="open" aria-controls="profile" :aria-label="t('admin.profile')" @click="open = !open">
      <span class="face" aria-hidden="true"><Icon name="user" /></span>
      <Icon name="down" />
    </button>
    <div v-show="open" id="profile" class="panel">
      <div class="who">
        <b>{{ user || 'Keymaster' }}</b>
        <small v-if="server">{{ t('admin.server_name', server) }}</small>
      </div>
      <fieldset>
        <legend>{{ t('menu.language') }}</legend>
        <button v-for="(name, code) in languages" :key="code" type="button" :aria-pressed="code === language" @click="setLanguage(String(code))">{{ name }}<Icon v-if="code === language" name="ok" /></button>
      </fieldset>
      <div class="actions">
        <RouterLink to="/#password"><Icon name="key" />{{ t('admin.password_change') }}</RouterLink>
        <button type="button" @click="emit('logout')"><Icon name="out" />{{ t('admin.logout') }}</button>
      </div>
      <p>{{ t('admin.wip') }}</p>
    </div>
  </div>
</template>

<style scoped>
.profile {
  position: relative;
}
.profile > button {
  gap: 4px;
  height: 36px;
  padding: 0 6px;
}
.face {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  background: var(--selected);
  color: var(--accent);
}
.panel {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  width: 272px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--card);
  box-shadow: 0 12px 32px #00000050;
}
.who,
.panel > p {
  padding: 12px 16px;
}
.who > * {
  display: block;
  overflow-wrap: anywhere;
}
fieldset,
.actions {
  display: grid;
  margin: 0;
  padding: 6px;
  border: 0;
  border-top: 1px solid var(--line);
}
legend {
  float: left;
  padding: 4px 10px;
  color: var(--muted);
  font-size: 12.5px;
}
.panel button,
.panel a {
  display: flex;
  align-items: center;
  justify-content: flex-start;
  gap: 10px;
  width: 100%;
  height: 34px;
  padding: 0 10px;
  border: 0;
  border-radius: 8px;
  background: none;
  color: var(--text);
  font-weight: 400;
  box-shadow: none;
}
.panel :is(button, a):hover {
  background: var(--hover);
  text-decoration: none;
}
fieldset .icon {
  margin-left: auto;
  color: var(--accent);
}
.actions .icon {
  width: 16px;
  height: 16px;
  color: var(--muted);
}
.panel > p {
  border-top: 1px solid var(--line);
  font-size: 12.5px;
  line-height: 16px;
}
</style>
