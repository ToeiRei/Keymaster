// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Everything the search of the whole app can lead to.

import { formatTime, hasText, type Session, type Setting, t, timestampDate } from '@keymaster/shared'
import { type Client, unusedFor } from './clients'
import type { IconName } from './Icon.vue'
import { rank, termsOf } from './match'
import { menu } from './router'

export interface Target {
  /** What it is, the id of a text. */
  group: string
  title: string
  hint?: string
  icon: IconName
  to: string
  /** Further words it is found by. */
  words?: string
  /** Moves it behind others that fit as well. */
  behind?: boolean
}

// Things to do that are only a part of a page: their address, the text that
// names them, the icon, and the page.
const parts: [string, string, IconName, string][] = [
  ['/clients?pair=1', 'admin.client_pair', 'plus', 'admin.clients'],
  ['/#password', 'admin.password_change', 'key', 'admin.status'],
  ['/sessions#locks', 'admin.locks', 'lock', 'admin.sessions'],
  ['/maintenance#backup', 'admin.backup', 'backup', 'admin.maintenance'],
  ['/maintenance#schedule', 'admin.schedule', 'backup', 'admin.maintenance'],
  ['/maintenance#restore', 'admin.restore', 'undo', 'admin.maintenance'],
  ['/maintenance#rotate', 'admin.rotate', 'key', 'admin.maintenance'],
  ['/maintenance#maintain', 'admin.maintain', 'database', 'admin.maintenance'],
  ['/database#move', 'admin.database_move', 'database', 'admin.database'],
  ['/settings#admin-passkeys', 'admin.passkeys', 'key', 'menu.settings'],
]

// texts such as admin.find_restore have further words for admin.restore
const wordsFor = (title: string) => {
  const id = `admin.find_${title.replace(/^\w+\./, '')}`
  return hasText(id) ? t(id) : ''
}

const pages = (): Target[] =>
  menu.flatMap(({ pages }) => pages).map((p) => ({ group: 'admin.find_pages', title: t(p.title), icon: p.icon, to: p.path, words: wordsFor(p.title) }))

const things = (): Target[] =>
  parts.map(([to, title, icon, page]) => ({ group: 'admin.find_things', title: t(title), hint: t(page), icon, to, words: wordsFor(title) }))

function ofClient(client: Client): Target[] {
  const { device, sessions } = client
  const states = [
    device.removed && t('admin.client_removed'),
    device.locked && t('admin.client_locked'),
    sessions.length && t('admin.client_connected'),
    unusedFor(client, new Date()) && t('admin.client_unused', unusedFor(client, new Date())),
  ].filter((s) => typeof s === 'string')
  const seen = device.lastSeen ? t('admin.client_seen', formatTime(timestampDate(device.lastSeen))) : t('admin.client_never')
  return [
    {
      group: 'admin.clients',
      title: device.name,
      hint: states.join(', ') || seen,
      icon: 'clients',
      to: `/clients/${device.id}`,
      words: [t('admin.client'), ...states, device.lastAddress, device.fingerprint].join(' '),
    },
    { group: 'admin.clients', title: t('admin.undo_title', device.name), icon: 'undo', to: `/clients/${device.id}/undo`, words: `${t('admin.client')} ${wordsFor('admin.undo')}`, behind: true },
  ]
}

/** What is known without asking the server for the words. */
export function targets(clients: Client[], sessions: Session[], settings: Setting[]): Target[] {
  return [
    ...pages(),
    ...things(),
    ...clients.flatMap(ofClient),
    ...sessions.map((s): Target => ({ group: 'admin.sessions', title: s.user, hint: `${s.address} · ${s.referer}`, icon: 'sessions', to: `/sessions?q=${encodeURIComponent(s.user)}`, words: `${s.address} ${s.referer}` })),
    ...settings.map((s): Target => ({ group: 'menu.settings', title: s.name, hint: s.values.join(', ') || '–', icon: 'settings', to: `/settings?q=${encodeURIComponent(s.name)}`, words: s.values.join(' ') })),
  ]
}

const most = 5

/** The targets that answer a question, best group first. Without one, where to go at all. */
export function find(all: Target[], query: string): Target[] {
  const terms = termsOf(query)
  if (!terms.length) return all.filter((x) => x.group === 'admin.find_pages' || x.group === 'admin.find_things')
  const ranked = all
    .map((target) => ({ target, rank: rank(terms, target.title, target.words) - (target.behind ? 1 : 0) }))
    .filter((r) => r.rank > 0)
    .sort((a, b) => b.rank - a.rank)
  // what fits far worse than the best only distracts
  const good = ranked.filter((r) => r.rank >= (ranked[0]?.rank ?? 0) * 0.45)
  const groups = [...new Set(good.map((r) => r.target.group))]
  return groups.flatMap((group) =>
    good
      .filter((r) => r.target.group === group)
      .slice(0, most)
      .map((r) => r.target),
  )
}
