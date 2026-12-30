// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { loggedIn } from './api'

export const supportsPasskeys = window.isSecureContext &&
  typeof window.PublicKeyCredential?.parseCreationOptionsFromJSON === 'function' &&
  typeof window.PublicKeyCredential?.parseRequestOptionsFromJSON === 'function' &&
  typeof window.PublicKeyCredential?.prototype.toJSON === 'function'

export interface Passkey {
  id: string
  name: string
  created: string
}

async function request<T>(path: string, input?: object): Promise<T> {
  const response = await fetch(new URL(path, document.baseURI), input === undefined ? {} : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
  if (response.status === 401 && !path.startsWith('passkeys/login/')) loggedIn.value = false
  if (!response.ok) throw new Error((await response.text()).trim())
  return (response.status === 204 ? undefined : await response.json()) as T
}

export async function passkeysEnabled() {
  return (await request<{ enabled: boolean }>('passkeys/status')).enabled
}

export const listPasskeys = () => request<Passkey[]>('passkeys')
export const removePasskey = (id: string) => request<void>('passkeys/remove', { id })

export async function addPasskey(name: string, password: string) {
  const { publicKey } = await request<{ publicKey: PublicKeyCredentialCreationOptionsJSON }>('passkeys/register/begin', { name, password })
  const credential = await navigator.credentials.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(publicKey) })
  if (!(credential instanceof PublicKeyCredential)) throw new Error()
  await request<void>('passkeys/register/finish', credential.toJSON() as object)
}

export async function signInWithPasskey() {
  const { publicKey } = await request<{ publicKey: PublicKeyCredentialRequestOptionsJSON }>('passkeys/login/begin', {})
  const credential = await navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(publicKey) })
  if (!(credential instanceof PublicKeyCredential)) throw new Error()
  await request<void>('passkeys/login/finish', credential.toJSON() as object)
}
