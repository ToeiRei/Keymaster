// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The admin UI of the Keymaster server.

// first of all, see there
import { code } from './link'
import { startLanguage } from '@keymaster/shared'
import { createApp } from 'vue'
import App from './App.vue'
import { admin, loggedIn, loginError } from './api'
import { router } from './router'
import './style.css'

await startLanguage()
if (code) {
  try {
    await admin.login({ with: { case: 'code', value: code } })
  } catch (e) {
    loginError.value = e
    loggedIn.value = false
  }
}
createApp(App).use(router).mount('#app')
