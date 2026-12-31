// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Calls to the server.

import { type DescMessage, type DescService, fromJson, type JsonValue, type MessageShape } from '@bufbuild/protobuf'
import { type Client, Code, ConnectError, createClient } from '@connectrpc/connect'
import { createConnectTransport } from '@connectrpc/connect-web'
import { ref, type Ref } from 'vue'
import { type Error as ApiError, ErrorSchema } from './gen/keymaster/v1/keymaster_pb'
import { errorText } from './text'

/** Makes the client of a service that is offered where this page is. */
export function connect<S extends DescService>(service: S): Client<S> {
  return createClient(service, createConnectTransport({ baseUrl: new URL('.', document.baseURI).href.replace(/\/$/, '') }))
}

/** Why a plain request failed. */
class RequestError extends Error {
  constructor(
    readonly status: number,
    readonly detail?: ApiError,
  ) {
    super(detail?.text ?? `HTTP ${status}`)
  }
}

/** Sends a plain request to an address beside this page; it fails like a call. */
export async function post(path: string, body?: Blob): Promise<Response> {
  const response = await fetch(new URL(path, document.baseURI), { method: 'POST', body })
  if (response.ok) return response
  let detail: ApiError | undefined
  try {
    detail = fromJson(ErrorSchema, (await response.json()) as JsonValue)
  } catch {
    // a proxy answered
  }
  throw new RequestError(response.status, detail)
}

/** Reads a message out of the answer to a plain request. */
export async function messageOf<D extends DescMessage>(schema: D, response: Response): Promise<MessageShape<D>> {
  return fromJson(schema, (await response.json()) as JsonValue)
}

function detailOf(error: unknown): ApiError | undefined {
  if (error instanceof ConnectError) return error.findDetails(ErrorSchema)[0]
  return error instanceof RequestError ? error.detail : undefined
}

/** The code of an error of the server, such as "password_needed". */
export function errorCode(error: unknown): string {
  return detailOf(error)?.code ?? ''
}

/** Tells why a call failed, for the user. */
export function describeError(error: unknown): string {
  const detail = detailOf(error)
  if (detail) return errorText(detail)
  if (error instanceof ConnectError) return error.rawMessage
  return error instanceof Error ? error.message : String(error)
}

/** Tells whether the call needs a login first. */
export function needsLogin(error: unknown): boolean {
  return error instanceof ConnectError ? error.code === Code.Unauthenticated : error instanceof RequestError && error.status === 401
}

export interface Call<A extends unknown[], T> {
  data: Ref<T | undefined>
  /** Why the last run failed, "" if it did not. */
  error: Ref<string>
  running: Ref<boolean>
  /** Makes the call; tells whether it worked. */
  run: (...args: A) => Promise<boolean>
}

/** Keeps what a page has to show about a call. */
export function useCall<A extends unknown[], T>(call: (...args: A) => Promise<T>): Call<A, T> {
  const data = ref() as Ref<T | undefined>
  const error = ref('')
  const running = ref(false)
  let latest = 0
  const run = async (...args: A): Promise<boolean> => {
    const mine = ++latest
    running.value = true
    try {
      const result = await call(...args)
      // an older answer must not replace a newer one
      if (mine === latest) [data.value, error.value] = [result, '']
      return true
    } catch (e) {
      if (mine === latest) error.value = describeError(e)
      return false
    } finally {
      if (mine === latest) running.value = false
    }
  }
  return { data, error, running, run }
}
