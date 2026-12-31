// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// What a rollback changes, record by record.

import { type AuditChange, RecordKind } from '@keymaster/shared'

export interface RecordChange {
  kind: RecordKind
  id: bigint
  /** What people call it, "" if the changes do not tell. */
  name: string
  /** Whether the record goes away, comes back or only differs. */
  what: 'gone' | 'back' | 'changed'
  fields: AuditChange[]
}

// Every record of a kind has one of these, so if they appear or go away, it does.
const needed: Partial<Record<RecordKind, string[]>> = {
  [RecordKind.PUBLIC_KEY]: ['data'],
  [RecordKind.ACCOUNT]: ['username'],
  [RecordKind.RULE]: ['publicKeyId', 'publicKeyTag'],
  [RecordKind.DEVICE]: ['data'],
}

function whatHappens(kind: RecordKind, fields: AuditChange[]): RecordChange['what'] {
  const parts = fields.filter((c) => needed[kind]?.includes(c.field))
  if (parts.length && parts.every((c) => !c.after)) return 'gone'
  if (parts.length && parts.every((c) => !c.before)) return 'back'
  return 'changed'
}

function nameOf(kind: RecordKind, fields: AuditChange[]): string {
  const value = (field: string) => {
    const change = fields.find((c) => c.field === field)
    return change?.after || change?.before || ''
  }
  switch (kind) {
    case RecordKind.PUBLIC_KEY:
      return value('comment')
    case RecordKind.ACCOUNT:
      return value('username') && value('host') ? `${value('username')}@${value('host')}` : ''
    case RecordKind.RULE:
      return value('publicKeyTag') && value('accountTag') ? `${value('publicKeyTag')} → ${value('accountTag')}` : ''
  }
  return ''
}

/** Puts the changes of each record together, in the order they came. */
export function perRecord(changes: readonly AuditChange[]): RecordChange[] {
  const records = new Map<string, AuditChange[]>()
  for (const c of changes) {
    const key = `${c.kind} ${c.id} ${c.name}`
    records.set(key, [...(records.get(key) ?? []), c])
  }
  return [...records.values()].flatMap((fields) => {
    const [first] = fields
    if (!first) return []
    const { kind, id, name } = first
    return [{ kind, id, name: name || nameOf(kind, fields), what: whatHappens(kind, fields), fields }]
  })
}
