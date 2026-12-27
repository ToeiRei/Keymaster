// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// the server that "npm run dev" works with
const server = process.env.KEYMASTER_ADMIN ?? 'http://127.0.0.1:8444'

export default defineConfig({
  plugins: [vue()],
  // it works under any path
  base: './',
  build: {
    // the content security policy allows no data: scripts, and no inline ones
    modulePreload: { polyfill: false },
    assetsInlineLimit: 0,
    // scripts/gen_notice.sh reads it
    license: { fileName: 'licenses.md' },
  },
  server: {
    proxy: { '/keymaster.v1.AdminService': { target: server, secure: false }, '/backup': { target: server, secure: false }, '/restore': { target: server, secure: false }, '/locales': { target: server, secure: false } },
  },
})
