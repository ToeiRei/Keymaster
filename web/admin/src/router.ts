// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The pages of the admin UI. Their addresses are behind the #, so the server
// needs to know none of them.

import { createRouter, createWebHashHistory } from 'vue-router'
import { loggedIn } from './api'
import ActivityPage from './pages/ActivityPage.vue'
import DatabasePage from './pages/DatabasePage.vue'
import DevicePage from './pages/DevicePage.vue'
import DevicesPage from './pages/DevicesPage.vue'
import LoginPage from './pages/LoginPage.vue'
import LogsPage from './pages/LogsPage.vue'
import MaintenancePage from './pages/MaintenancePage.vue'
import SessionsPage from './pages/SessionsPage.vue'
import SettingsPage from './pages/SettingsPage.vue'
import StatusPage from './pages/StatusPage.vue'

/** The pages of the menu, with the ids of their names. */
export const pages = [
  { path: '/', component: StatusPage, title: 'admin.status' },
  { path: '/devices', component: DevicesPage, title: 'devices.entity_plural' },
  { path: '/sessions', component: SessionsPage, title: 'admin.sessions' },
  { path: '/maintenance', component: MaintenancePage, title: 'admin.maintenance' },
  { path: '/database', component: DatabasePage, title: 'admin.database' },
  { path: '/activity', component: ActivityPage, title: 'admin.activity' },
  { path: '/logs', component: LogsPage, title: 'admin.logs' },
  { path: '/settings', component: SettingsPage, title: 'menu.settings' },
]

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    ...pages.map(({ path, component }) => ({ path, component })),
    { path: '/devices/:id(\\d+)', component: DevicePage, props: true },
    { path: '/login', component: LoginPage },
    { path: '/:rest(.*)', redirect: '/' },
  ],
})

router.beforeEach((to) => loggedIn.value || to.path === '/login' || '/login')
