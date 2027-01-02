import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  discardSessionNotes,
  loadMode,
  loadNote,
  MODE_KEY,
  NOTE_KEY,
  saveMode,
  saveNote,
} from '../storage'

afterEach(() => {
  localStorage.clear()
  vi.restoreAllMocks()
})

describe('notepad storage', () => {
  it('keeps one global note and removes the entry when it is emptied', () => {
    expect(loadNote()).toBe('')
    saveNote('red 5 is gone')
    expect(loadNote()).toBe('red 5 is gone')
    saveNote('')
    expect(localStorage.getItem(NOTE_KEY)).toBeNull()
  })

  it('keeps the mode, pinned until one is stored or when it is unreadable', () => {
    expect(loadMode()).toBe('pinned')
    saveMode('floating')
    expect(loadMode()).toBe('floating')
    localStorage.setItem(MODE_KEY, '"sideways"')
    expect(loadMode()).toBe('pinned')
  })

  it('drops every per-session entry and nothing else', () => {
    localStorage.setItem('recess:notepad:s1', 'a')
    localStorage.setItem('recess:notepad:s2', 'b')
    saveNote('kept')
    discardSessionNotes()
    expect(localStorage.getItem('recess:notepad:s1')).toBeNull()
    expect(localStorage.getItem('recess:notepad:s2')).toBeNull()
    expect(loadNote()).toBe('kept')
  })

  it('works without storage', () => {
    for (const method of ['getItem', 'setItem', 'removeItem', 'key'] as const) {
      vi.spyOn(Storage.prototype, method).mockImplementation(() => {
        throw new Error('denied')
      })
    }
    expect(loadNote()).toBe('')
    expect(loadMode()).toBe('pinned')
    expect(() => saveNote('x')).not.toThrow()
    expect(() => saveNote('')).not.toThrow()
    expect(() => saveMode('floating')).not.toThrow()
    expect(() => discardSessionNotes()).not.toThrow()
  })
})
