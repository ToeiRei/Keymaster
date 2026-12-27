// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The server, as the pages use it.

import { AdminService, connect, needsLogin } from '@keymaster/shared'
import { ref, shallowRef } from 'vue'

export const admin = connect(AdminService)

/** Whether the browser is logged in, as far as the last call told. */
export const loggedIn = ref(true)

/** Why a login link did not work. */
export const loginError = shallowRef<unknown>()

/** Passes a call on, and notices when it needs a login. */
export async function guarded<T>(call: Promise<T>): Promise<T> {
  try {
    const result = await call
    loggedIn.value = true
    return result
  } catch (e) {
    if (needsLogin(e)) loggedIn.value = false
    throw e
  }
}
