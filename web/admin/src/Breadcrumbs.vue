<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Where the page is, and the way back up.
import { t } from '@keymaster/shared'
import { computed, watchEffect } from 'vue'
import { useRoute } from 'vue-router'
import { names } from './clients'
import Icon from './Icon.vue'
import { menu } from './router'

const route = useRoute()
const crumbs = computed(() => {
  const page = menu.flatMap(({ pages }) => pages).find(({ path }) => path !== '/' && `${route.path}/`.startsWith(`${path}/`))
  if (!page) return []
  const list = [{ title: t(page.title), to: page.path }]
  const id = route.params.id
  if (typeof id === 'string' && id) {
    list.push({ title: names.value.get(id) ?? `#${id}`, to: `/clients/${id}` })
    if (route.path.endsWith('/undo')) list.push({ title: t('admin.undo'), to: route.path })
  }
  return list
})
// tabs and the history of the browser tell pages apart, too
watchEffect(() => {
  document.title = [...crumbs.value.map((c) => c.title).reverse(), 'Keymaster'].join(' · ')
})
</script>

<template>
  <nav class="crumbs" :aria-label="t('admin.breadcrumbs')">
    <ol>
      <li>
        <span v-if="!crumbs.length" aria-current="page"><Icon name="status" />{{ t('admin.status') }}</span>
        <RouterLink v-else to="/" :aria-label="t('admin.status')" :title="t('admin.status')"><Icon name="status" /></RouterLink>
      </li>
      <li v-for="(c, i) in crumbs" :key="c.to">
        <Icon name="arrow" />
        <span v-if="i === crumbs.length - 1" aria-current="page">{{ c.title }}</span>
        <RouterLink v-else :to="c.to">{{ c.title }}</RouterLink>
      </li>
    </ol>
  </nav>
</template>

<style scoped>
.crumbs {
  flex: 1;
  min-width: 0;
}
ol {
  display: flex;
  align-items: center;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
}
li:first-child {
  flex: none;
}
li > .icon {
  width: 14px;
  height: 14px;
  color: var(--muted);
}
a,
span {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 28px;
  padding: 0 6px;
  border-radius: 6px;
  color: var(--muted);
  white-space: nowrap;
}
li:not(:first-child) > :is(a, span) {
  display: block;
  overflow: hidden;
  line-height: 28px;
  text-overflow: ellipsis;
}
a:hover {
  background: var(--hover);
  color: var(--text);
  text-decoration: none;
}
span {
  color: var(--text);
  font-weight: 600;
}
a .icon,
span .icon {
  width: 16px;
  height: 16px;
}
/* a phone has room for the page and the one above it */
@media (max-width: 860px) {
  li:not(:nth-last-child(-n + 2)),
  li:nth-last-child(2) > .icon:first-child {
    display: none;
  }
  li:nth-last-child(2) {
    flex: 0 0 auto;
    max-width: 45%;
  }
}
</style>
