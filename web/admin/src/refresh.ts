// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Pages that keep up with the server.

import { onUnmounted } from 'vue'

/** For calls nobody asked for: they do not keep the browser logged in. */
export const byItself = { headers: { 'Keymaster-Refresh': '1' } }

/**
 * Calls load now, and again every few seconds while the page is seen; every
 * second while something is under way.
 */
export function useRefresh(load: (options?: typeof byItself) => Promise<unknown>, busy: () => boolean = () => false): void {
  void load()
  let seconds = 0
  const timer = setInterval(() => {
    if (document.hidden || (++seconds % 5 !== 0 && !busy())) return
    void load(byItself)
  }, 1000)
  onUnmounted(() => clearInterval(timer))
}
