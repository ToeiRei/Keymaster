// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The activity: what is called how, and looking for it.

import { type AuditLog, hasText, t, textsUnder } from '@keymaster/shared'
import { admin, guarded } from './api'
import { fit, termsOf } from './match'

const prefix = 'audit.action.'

export const actionName = (e: AuditLog) => (hasText(prefix + e.action) ? t(prefix + e.action) : e.action)

/** Lists entries from after on, those that match the query if there is one. */
export function listActivity(options: { query?: string; all?: boolean; device?: bigint; after?: bigint; limit: number }) {
  const names = Object.entries(textsUnder(prefix))
  // the server knows the entries, but not what actions are called here
  const terms = termsOf(options.query ?? '').map((term) => ({
    text: term.text,
    actions: names.filter(([, name]) => fit(term, name) >= 4).map(([action]) => action),
  }))
  return guarded(admin.listActivity({ after: options.after ?? 0n, limit: BigInt(options.limit), device: options.device ?? 0n, all: options.all ?? false, terms }))
}
