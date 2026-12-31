// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// How Go prints: the texts of the locale files are written for fmt.Sprintf.

/** What Go's %q makes of a string, for the characters texts have. */
function quote(s: string): string {
  return JSON.stringify(s).replace(/\\u([0-9a-f]{4})/g, (_, hex: string) => (hex.startsWith('00') ? `\\x${hex.slice(2)}` : `\\u${hex}`))
}

/**
 * Fills args into a text of the locale files. It knows the verbs they use:
 * %s %v %d %q %w %%, and %[2]s to pick an argument.
 */
export function format(text: string, args: readonly unknown[]): string {
  if (args.length === 0) return text
  let next = 0
  return text.replace(/%(?:\[(\d+)\])?([svdqw%])/g, (verb, index: string | undefined, kind: string) => {
    if (kind === '%') return '%'
    if (index !== undefined) next = Number(index) - 1
    if (next >= args.length) return `%!${kind}(MISSING)`
    const arg = args[next++]
    if (kind === 'q') return quote(String(arg))
    return arg === undefined || arg === null ? verb : String(arg)
  })
}
