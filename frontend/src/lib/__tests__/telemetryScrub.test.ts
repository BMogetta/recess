import { describe, expect, it } from 'vitest'
import {
  consoleBody,
  MAX_BODY_LENGTH,
  MAX_STACK_LENGTH,
  MAX_VALUE_LENGTH,
  pathTemplate,
  scrubAttributes,
  scrubText,
} from '../telemetryScrub'

const ID = '0b6f8a0e-1c2d-4e5f-8a9b-0c1d2e3f4a5b'

describe('scrubText', () => {
  it('replaces UUIDs, emails and long tokens', () => {
    // Built at run time: a literal token-shaped string trips the secret scanner.
    const token = ['header', 'payload'.repeat(5), 'signature'].join('.')
    expect(scrubText(`room ${ID} for ana.perez+x@example.com token ${token}`)).toBe(
      'room <uuid> for <email> token <redacted>',
    )
  })

  it('keeps ordinary text', () => {
    expect(scrubText('Failed to load room: HTTP 404')).toBe('Failed to load room: HTTP 404')
  })
})

describe('consoleBody', () => {
  it('describes objects by type only, never their content', () => {
    const body = consoleBody(['save failed', { username: 'ana', message: 'secret' }, [1, 2, 3]])
    expect(body).toBe('save failed [Object] [array(3)]')
    expect(body).not.toContain('ana')
  })

  it('keeps error names and scrubbed messages', () => {
    expect(consoleBody([new TypeError(`no player ${ID}`)])).toBe('TypeError: no player <uuid>')
  })

  it('formats primitives', () => {
    expect(consoleBody(['count', 3, true, null, undefined])).toBe('count 3 true null undefined')
  })

  it('cuts each value and the whole body', () => {
    const long = 'word '.repeat(100)
    const one = consoleBody([long])
    expect(one.length).toBeLessThanOrEqual(MAX_VALUE_LENGTH + '…[truncated]'.length)
    expect(one.endsWith('…[truncated]')).toBe(true)

    const body = consoleBody(Array.from({ length: 20 }, () => long))
    expect(body.length).toBeLessThanOrEqual(MAX_BODY_LENGTH + '…[truncated]'.length)
  })
})

describe('scrubAttributes', () => {
  it('scrubs every value and keeps longer stacks', () => {
    const stack = `at f (${'x '.repeat(2000)})`
    const out = scrubAttributes({ 'error.source': `/rooms/${ID}`, 'error.stack': stack })
    expect(out['error.source']).toBe('/rooms/<uuid>')
    expect(out['error.stack'].length).toBeGreaterThan(MAX_BODY_LENGTH)
    expect(out['error.stack'].length).toBeLessThanOrEqual(MAX_STACK_LENGTH + '…[truncated]'.length)
  })
})

describe('pathTemplate', () => {
  it.each([
    [`/rooms/${ID}/leave`, '/rooms/{id}/leave'],
    [`/players/${ID}/friends/${ID}/accept`, '/players/{id}/friends/{id}/accept'],
    ['/rooms?limit=20&offset=40', '/rooms'],
    ['/players/search?username=ana', '/players/search'],
    [
      `/admin/allowed-emails/${encodeURIComponent('ana@example.com')}`,
      '/admin/allowed-emails/{email}',
    ],
    ['/admin/bans/42', '/admin/bans/{n}'],
    [`/feedback/${'a'.repeat(40)}/status`, '/feedback/{value}/status'],
    ['/games/tictactoe/scenarios', '/games/tictactoe/scenarios'],
    ['/rooms/%E0%A4%A/x', '/rooms/{value}/x'],
  ])('%s -> %s', (path, want) => {
    expect(pathTemplate(path)).toBe(want)
  })
})
