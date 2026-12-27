// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Pages that keep up with the server.

import { onUnmounted } from 'vue'

/** For calls nobody asked for: they do not keep the browser logged in. */
export const byItself = { headers: { 'Keymaster-Refresh': '1' } }

/** Calls load now, and again every few seconds while the page is seen. */
export function useRefresh(load: (options?: typeof byItself) => Promise<unknown>): void {
  void load()
  const timer = setInterval(() => {
    if (!document.hidden) void load(byItself)
  }, 5000)
  onUnmounted(() => clearInterval(timer))
}
