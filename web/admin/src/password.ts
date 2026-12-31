// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The server's password, which some actions need again.

import { errorCode } from '@keymaster/shared'
import { shallowRef } from 'vue'

/** Tells whether devices take a new password, but not the login here; see CheckAdminPassword in api/admin.go. */
export const onlyForDevices = (password: string) => [...password].length >= 6 && ([...password].length < 10 || /^[0-9]*$/.test(password))

/** What waits for the password: true once it was given, false if not. */
export const asking = shallowRef<(given: boolean) => void>()

/** Makes a call; if it needs the password, asks and tries once more. */
export async function withPassword<T>(call: () => Promise<T>): Promise<T> {
  try {
    return await call()
  } catch (e) {
    if (errorCode(e) !== 'password_needed') throw e
    asking.value?.(false)
    const given = await new Promise<boolean>((resolve) => (asking.value = resolve))
    asking.value = undefined
    if (!given) throw e
    return await call()
  }
}
