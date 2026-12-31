// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The pages of the admin UI. Their addresses are behind the #, so the server
// needs to know none of them.

import { createRouter, createWebHashHistory } from 'vue-router'
import type { Component } from 'vue'
import { loggedIn } from './api'
import type { IconName } from './Icon.vue'
import ActivityPage from './pages/ActivityPage.vue'
import ClientsPage from './pages/ClientsPage.vue'
import DatabasePage from './pages/DatabasePage.vue'
import LoginPage from './pages/LoginPage.vue'
import LogsPage from './pages/LogsPage.vue'
import MaintenancePage from './pages/MaintenancePage.vue'
import SessionsPage from './pages/SessionsPage.vue'
import SettingsPage from './pages/SettingsPage.vue'
import StatusPage from './pages/StatusPage.vue'
import UndoPage from './pages/UndoPage.vue'

interface Page {
  path: string
  component: Component
  /** The id of its name. */
  title: string
  icon: IconName
}

/** The pages of the menu, in groups. */
export const menu: { title: string; pages: Page[] }[] = [
  { title: '', pages: [{ path: '/', component: StatusPage, title: 'admin.status', icon: 'status' }] },
  {
    title: 'admin.group_access',
    pages: [
      { path: '/clients', component: ClientsPage, title: 'admin.clients', icon: 'clients' },
      { path: '/sessions', component: SessionsPage, title: 'admin.sessions', icon: 'sessions' },
    ],
  },
  { title: 'admin.group_operations', pages: [{ path: '/maintenance', component: MaintenancePage, title: 'admin.maintenance', icon: 'backup' }] },
  {
    title: 'admin.group_system',
    pages: [
      { path: '/database', component: DatabasePage, title: 'admin.database', icon: 'database' },
      { path: '/logs', component: LogsPage, title: 'admin.logs', icon: 'logs' },
      { path: '/activity', component: ActivityPage, title: 'admin.activity', icon: 'activity' },
      { path: '/settings', component: SettingsPage, title: 'menu.settings', icon: 'settings' },
    ],
  },
]

// pages without "designed" get their distances from style.css
const designed = { designed: true }
const tables = ['/sessions', '/activity', '/logs', '/settings']
const simple = menu.flatMap(({ pages }) => pages).filter(({ path }) => path !== '/clients')

/** Waits for a part of a page, which often needs an answer of the server first. */
async function appears(selector: string): Promise<HTMLElement | undefined> {
  for (let tries = 0; tries < 40; tries++) {
    const part = document.querySelector<HTMLElement>(selector)
    if (part) return part
    await new Promise((done) => setTimeout(done, 50))
  }
  return undefined
}

export const router = createRouter({
  history: createWebHashHistory(),
  async scrollBehavior(to, from, saved) {
    if (saved) return saved
    if (!to.hash) return to.matched[0] === from.matched[0] ? false : { top: 0 }
    const part = await appears(`#${CSS.escape(to.hash.slice(1))}`)
    part?.focus({ preventScroll: true })
    return part ? { el: part, top: 72 } : false
  },
  routes: [
    ...simple.map(({ path, component }) => ({ path, component, meta: { designed: tables.includes(path) } })),
    { path: '/clients/:id(\\d+)?', component: ClientsPage, props: true, meta: designed },
    { path: '/clients/:id(\\d+)/undo', component: UndoPage, props: (to) => ({ id: to.params.id, day: to.query.since }), meta: designed },
    { path: '/login', component: LoginPage },
    { path: '/:rest(.*)', redirect: '/' },
  ],
})

router.beforeEach((to) => loggedIn.value || to.path === '/login' || '/login')
