import { expect } from 'vitest'
import type { WsEvent } from '@/lib/ws'

/**
 * Every key of T, listed as an object so the compiler rejects a missing or an
 * unknown one: renaming a field of the frontend type breaks the list.
 */
export type KeyList<T> = Record<keyof Required<T>, true>

/**
 * Fails when the server's value carries a key the frontend type does not
 * declare: a field renamed on the server shows up here as an unknown key.
 */
export function expectKnownKeys(value: unknown, keys: object, where: string) {
  expect(value, where).toBeTypeOf('object')
  const known = Object.keys(keys)
  const unknown = Object.keys(value as object).filter(k => !known.includes(k))
  expect(unknown, `${where}: keys the frontend type does not declare`).toEqual([])
}

/**
 * A WebSocket event as the server encodes it, read from a Go golden file. The
 * cast is checked by the tests that use it, not by the compiler.
 */
export function wireEvent<T extends WsEvent['type']>(
  json: unknown,
  type: T,
): Extract<WsEvent, { type: T }> {
  const event = json as { type: string; payload: unknown }
  expect(event.type).toBe(type)
  return event as Extract<WsEvent, { type: T }>
}
