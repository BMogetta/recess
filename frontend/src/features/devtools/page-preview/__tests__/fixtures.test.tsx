import { render } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { GameShowcase } from '@/features/lobby/components/GameShowcase'
import { GAMES } from '../fixtures'

afterEach(() => {
  vi.restoreAllMocks()
})

describe('page preview fixtures', () => {
  // The lobby keys its game tiles by id: a repeated id makes React warn and
  // may drop or duplicate a tile in the preview.
  it('lists each game once, so the lobby renders without duplicate keys', () => {
    const errors = vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <GameShowcase games={GAMES} selectedId={GAMES[0].id} onSelect={() => {}}>
        <button type='button'>action</button>
      </GameShowcase>,
    )
    const keyWarnings = errors.mock.calls.filter(args =>
      args.some(a => String(a).includes('same key')),
    )
    expect(keyWarnings).toEqual([])
    const ids = GAMES.map(g => g.id)
    expect(new Set(ids).size).toBe(ids.length)
  })
})
