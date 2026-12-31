// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The locale files of Keymaster, which the server offers as JSON.

import { ref } from 'vue'
import { format } from './format'

const stored = 'keymaster_language'

const texts = ref<Record<string, string>>({})

/** The current language, and the names of all by their code. */
export const language = ref('en')
export const languages = ref<Record<string, string>>({})

async function load<T>(name: string): Promise<T> {
  const response = await fetch(new URL(`locales/${name}.json`, document.baseURI))
  if (!response.ok) throw new Error(`${name}: ${response.status}`)
  return (await response.json()) as T
}

/** Switches the language, and remembers it in this browser. */
export async function setLanguage(code: string): Promise<void> {
  texts.value = await load(code.toLowerCase())
  language.value = code
  document.documentElement.lang = code
  localStorage.setItem(stored, code)
}

/** Loads the language chosen before, or the one the browser prefers. */
export async function startLanguage(): Promise<void> {
  languages.value = await load('index')
  const wanted = [localStorage.getItem(stored) ?? '', ...navigator.languages.flatMap((l) => [l, l.split('-')[0] ?? ''])]
  await setLanguage(wanted.find((l) => l in languages.value) ?? 'en')
}

/** Returns the text named id with args filled in; the id if there is none. */
export function t(id: string, ...args: unknown[]): string {
  return format(texts.value[id] ?? id, args)
}

/** Whether there is a text named id. */
export function hasText(id: string): boolean {
  return id in texts.value
}

/** All texts whose ids start with prefix, by the rest of their ids. */
export function textsUnder(prefix: string): Record<string, string> {
  return Object.fromEntries(Object.entries(texts.value).flatMap(([id, text]) => (id.startsWith(prefix) ? [[id.slice(prefix.length), text]] : [])))
}

/** Returns the text named id for n things, with n and args filled in. For one thing it is id_one. */
export function tn(id: string, n: number, ...args: unknown[]): string {
  return n === 1 ? t(`${id}_one`, ...args) : t(id, n, ...args)
}

// Old English has no rules of its own
const locale = () => (language.value.startsWith('art-') ? 'en' : language.value)

/** Prints a time as people in the current language write it. */
export function formatTime(time: Date): string {
  return new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'medium' }).format(time)
}

/** Prints the parts of a day, such as "Mon, 28 Dec". */
export function formatDay(time: Date, parts: Intl.DateTimeFormatOptions = { weekday: 'short', day: 'numeric', month: 'short' }): string {
  return new Intl.DateTimeFormat(locale(), parts).format(time)
}
