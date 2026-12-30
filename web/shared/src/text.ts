// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Texts and errors of the server, in the language of the browser.

import { durationMs, timestampDate } from '@bufbuild/protobuf/wkt'
import type { Error as ApiError, Message, Text, Value } from './gen/keymaster/v1/keymaster_pb'
import { formatTime, t } from './i18n'

function message(m: Message): string {
  return t(m.id, ...m.args.map(value))
}

function value({ kind }: Value): string | number | bigint | boolean {
  switch (kind.case) {
    case 'time':
      return formatTime(timestampDate(kind.value))
    case 'duration':
      return `${durationMs(kind.value) / 1000} s`
    case 'text':
      return textOf(kind.value)
    case 'error':
      return errorText(kind.value)
    case undefined:
      return ''
    default:
      return kind.value
  }
}

/** Renders a text of the server. */
export function textOf(text: Text | undefined): string {
  const kind = text?.kind
  switch (kind?.case) {
    case 'raw':
      return kind.value
    case 'message':
      return message(kind.value)
    case 'joined':
      return kind.value.parts.map(textOf).join(kind.value.separator)
    default:
      return ''
  }
}

/** Renders an error of the server. */
export function errorText(error: ApiError): string {
  return error.message ? message(error.message) : error.text
}
