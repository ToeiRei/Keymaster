// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { create, toBinary } from '@bufbuild/protobuf'
import { Code, ConnectError } from '@connectrpc/connect'
import { ErrorSchema } from '@keymaster/shared'
import { expect, test } from 'vitest'
import { asking, onlyForDevices, withPassword } from './password'

function failure(code: string): ConnectError {
  const e = new ConnectError('no', Code.PermissionDenied)
  e.details.push({ type: ErrorSchema.typeName, value: toBinary(ErrorSchema, create(ErrorSchema, { code })) })
  return e
}

test('it asks once and goes on', async () => {
  let calls = 0
  const result = withPassword(async () => {
    if (++calls === 1) throw failure('password_needed')
    return 'done'
  })
  await Promise.resolve()
  expect(asking.value).toBeDefined()
  asking.value?.(true)
  expect(await result).toBe('done')
  expect(calls).toBe(2)
  expect(asking.value).toBeUndefined()
})

test('without the password nothing happens', async () => {
  let calls = 0
  const result = withPassword(async () => {
    calls++
    throw failure('password_needed')
  })
  await Promise.resolve()
  asking.value?.(false)
  await expect(result).rejects.toThrow()
  expect(calls).toBe(1)
})

test('other errors are not about the password', async () => {
  await expect(withPassword(() => Promise.reject(failure('busy')))).rejects.toThrow()
  expect(asking.value).toBeUndefined()
})

test('it knows the passwords that do not open this page', () => {
  expect(['123456', 'horse123', '1234567890123'].filter(onlyForDevices)).toHaveLength(3)
  // removed, refused anyway, good ones
  expect(['', 'short', 'correct horse', 'pässwörter'].filter(onlyForDevices)).toEqual([])
})
