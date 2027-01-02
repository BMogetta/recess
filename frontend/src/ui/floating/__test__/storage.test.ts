import { afterEach, describe, expect, it, vi } from 'vitest'
import { loadStored, saveStored } from '../storage'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

const asNumber = (v: unknown) => (typeof v === 'number' ? v : null)

describe('floating window storage', () => {
  it('keeps a value as JSON and reads it back through the parser', () => {
    saveStored('k', 42)
    expect(localStorage.getItem('k')).toBe('42')
    expect(loadStored('k', asNumber)).toBe(42)
  })

  it('reads nothing for a missing key, invalid JSON or a value the parser refuses', () => {
    expect(loadStored('missing', asNumber)).toBeNull()
    localStorage.setItem('bad', '{not json')
    expect(loadStored('bad', asNumber)).toBeNull()
    localStorage.setItem('other', '"text"')
    expect(loadStored('other', asNumber)).toBeNull()
  })

  it('works without storage', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('full')
    })
    expect(() => saveStored('k', 1)).not.toThrow()
    expect(loadStored('k', asNumber)).toBeNull()
  })
})
