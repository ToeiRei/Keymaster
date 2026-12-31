// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

import { create } from '@bufbuild/protobuf'
import { AuditChangeSchema, RecordKind } from '@keymaster/shared'
import { expect, test } from 'vitest'
import { perRecord } from './changes'

const change = (kind: RecordKind, id: number, field: string, before: string, after: string) => create(AuditChangeSchema, { kind, id: BigInt(id), field, before, after })
const short = (changes: Parameters<typeof perRecord>[0]) => perRecord(changes).map((r) => `${r.name}: ${r.what}`)

test('a record that is new goes away, a deleted one comes back', () => {
  const { PUBLIC_KEY, ACCOUNT, RULE } = RecordKind
  expect(
    short([
      change(PUBLIC_KEY, 1, 'data', 'AAAA', ''),
      change(PUBLIC_KEY, 1, 'comment', 'ada@laptop', ''),
      change(ACCOUNT, 1, 'username', '', 'root'),
      change(ACCOUNT, 1, 'host', '', 'db-01'),
      change(RULE, 1, 'publicKeyTag', '', 'admins'),
      change(RULE, 1, 'accountTag', '', 'prod'),
    ]),
  ).toEqual(['ada@laptop: gone', 'root@db-01: back', 'admins → prod: back'])
})

test('an emptied value does not remove its record', () => {
  expect(short([change(RecordKind.PUBLIC_KEY, 1, 'comment', 'ada@laptop', '')])).toEqual(['ada@laptop: changed'])
  expect(short([change(RecordKind.ACCOUNT, 1, 'tag', 'prod', '')])).toEqual([': changed'])
})
