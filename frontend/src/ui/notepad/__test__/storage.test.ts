import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearNotes, loadNotes, NOTES_MAX_AGE_MS, pruneNotes, saveNotes } from '../storage'

afterEach(() => {
  localStorage.clear()
  vi.restoreAllMocks()
})

describe('notepad storage', () => {
  it('keeps notes per session', () => {
    saveNotes('s1', 'red 5 is gone')
    saveNotes('s2', 'bluffs a lot')
    expect(loadNotes('s1')).toBe('red 5 is gone')
    expect(loadNotes('s2')).toBe('bluffs a lot')
    expect(loadNotes('s3')).toBe('')
  })

  it('removes the entry for empty notes and on clear', () => {
    saveNotes('s1', 'x')
    saveNotes('s1', '')
    expect(localStorage.getItem('recess:notepad:s1')).toBeNull()
    saveNotes('s2', 'y')
    clearNotes('s2')
    expect(loadNotes('s2')).toBe('')
  })

  it('reads unreadable entries as no notes', () => {
    localStorage.setItem('recess:notepad:s1', '{not json')
    localStorage.setItem('recess:notepad:s2', JSON.stringify({ text: 3 }))
    expect(loadNotes('s1')).toBe('')
    expect(loadNotes('s2')).toBe('')
  })

  it('prunes old and unreadable entries only', () => {
    const now = 10 * NOTES_MAX_AGE_MS
    saveNotes('old', 'a', now - NOTES_MAX_AGE_MS - 1)
    saveNotes('fresh', 'b', now - 1000)
    localStorage.setItem('recess:notepad:bad', 'nope')
    localStorage.setItem('recess:emoji-recents', '[]')
    pruneNotes(now)
    expect(loadNotes('old')).toBe('')
    expect(loadNotes('fresh')).toBe('b')
    expect(localStorage.getItem('recess:notepad:bad')).toBeNull()
    expect(localStorage.getItem('recess:emoji-recents')).toBe('[]')
  })

  it('works without storage', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => {
      throw new Error('denied')
    })
    expect(() => saveNotes('s1', 'x')).not.toThrow()
    expect(loadNotes('s1')).toBe('')
    expect(() => clearNotes('s1')).not.toThrow()
    expect(() => pruneNotes()).not.toThrow()
  })
})
