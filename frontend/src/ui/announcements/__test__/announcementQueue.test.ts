import { describe, expect, it } from 'vitest'
import {
  ANNOUNCE_SHOW_MS,
  advanceAnnouncements,
  emptyAnnouncementQueue,
  enqueueAnnouncements,
  nextExpiry,
} from '../announcementQueue'

const a = (key: string, playerId = 'p1') => ({ key, playerId, text: `line ${key}` })

describe('announcementQueue', () => {
  it('shows a new line for ten seconds, then drops it', () => {
    let q = enqueueAnnouncements(emptyAnnouncementQueue(), [a('1')])
    q = advanceAnnouncements(q, 1000)
    expect(q.shown.map(s => s.key)).toEqual(['1'])
    expect(nextExpiry(q)).toBe(1000 + ANNOUNCE_SHOW_MS)
    q = advanceAnnouncements(q, 1000 + ANNOUNCE_SHOW_MS)
    expect(q.shown).toEqual([])
    expect(nextExpiry(q)).toBeNull()
  })

  it('never queues a key twice', () => {
    let q = enqueueAnnouncements(emptyAnnouncementQueue(), [a('1')])
    q = advanceAnnouncements(q, 0)
    const again = enqueueAnnouncements(q, [a('1')])
    expect(again).toBe(q)
  })

  it('queues lines beyond two per seat instead of replacing them', () => {
    let q = enqueueAnnouncements(emptyAnnouncementQueue(), [a('1'), a('2'), a('3'), a('x', 'p2')])
    q = advanceAnnouncements(q, 0)
    expect(q.shown.map(s => s.key)).toEqual(['1', '2', 'x'])
    expect(q.waiting.map(s => s.key)).toEqual(['3'])
    q = advanceAnnouncements(q, ANNOUNCE_SHOW_MS)
    expect(q.shown.map(s => s.key)).toEqual(['3'])
    expect(q.shown[0].until).toBe(2 * ANNOUNCE_SHOW_MS)
  })

  it('repeats only the newest line when a page opens mid-game', () => {
    const q = enqueueAnnouncements(emptyAnnouncementQueue(), [a('1'), a('2')], true)
    expect(q.waiting.map(s => s.key)).toEqual(['2'])
    // The older line counts as said: it never shows later.
    expect(enqueueAnnouncements(q, [a('1'), a('2')])).toBe(q)
  })

  it('takes new wording for a line already queued (a language switch)', () => {
    let q = enqueueAnnouncements(emptyAnnouncementQueue(), [a('1'), a('2'), a('3')])
    q = advanceAnnouncements(q, 0)
    q = enqueueAnnouncements(q, [
      { ...a('1'), text: 'Paso' },
      { ...a('3'), text: 'Pujo 3' },
    ])
    expect(q.shown.map(s => s.text)).toEqual(['Paso', 'line 2'])
    expect(q.waiting.map(s => s.text)).toEqual(['Pujo 3'])
  })

  it('returns the same queue when nothing changes', () => {
    const q = advanceAnnouncements(emptyAnnouncementQueue(), 5)
    expect(advanceAnnouncements(q, 6)).toBe(q)
  })
})
