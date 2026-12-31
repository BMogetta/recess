import { describe, expect, it } from 'vitest'
import { bureaucracyFixture } from '@/features/devtools/games-preview/bureaucracyFixtures'
import { DOSSIER_ART } from '../cardData'
import { oneAway, opponentsOf, uninvolved, unplacedCopies } from '../logic'
import { bureaucracySoundEvents } from '../sounds'
import { DOSSIER_TYPES } from '../types'

describe('dossier art', () => {
  it('gives every type its own glyph, stamp frame, code and hue', () => {
    for (const key of ['glyph', 'frame', 'code', 'tint'] as const) {
      const values = DOSSIER_TYPES.map(t => DOSSIER_ART[t][key])
      expect(new Set(values).size, key).toBe(DOSSIER_TYPES.length)
    }
  })
})

describe('bureaucracy logic', () => {
  it('orders opponents from the seat after the viewer', () => {
    expect(opponentsOf(['a', 'b', 'c', 'd'], 'c')).toEqual(['d', 'a', 'b'])
    expect(opponentsOf(['a', 'b'], 'x')).toEqual(['a', 'b'])
  })

  it('lists the players the card can still go to', () => {
    const { state } = bureaucracyFixture('mid')
    expect(uninvolved(state, 'p-local')).toEqual(['p-lin', 'p-moe'])
  })

  it('counts the copies of a type the viewer cannot place', () => {
    const { state } = bureaucracyFixture('mid')
    // 8 Subpoenas: one in the own hand, three in Lin's tray.
    expect(unplacedCopies(state, 'p-local', 'subpoena')).toBe(4)
    expect(oneAway(state, 'p-lin', 'subpoena')).toBe(true)
    expect(oneAway(state, 'p-lin', 'tax_audit')).toBe(false)
  })
})

describe('bureaucracy sound events', () => {
  it('deals on a fresh table only', () => {
    expect(bureaucracySoundEvents(null, bureaucracyFixture('start').state)).toEqual(['deal'])
    expect(bureaucracySoundEvents(null, bureaucracyFixture('mid').state)).toEqual([])
  })

  it('sounds an offer, a look, a pass and a verdict', () => {
    const idle = bureaucracyFixture('myTurn').state
    const offered = bureaucracyFixture('opponentTurn').state
    expect(bureaucracySoundEvents(idle, offered)).toEqual(['offer'])

    const responding = bureaucracyFixture('mid').state
    const looked = structuredClone(responding)
    looked.round?.seen_by.push('p-local')
    expect(bureaucracySoundEvents(responding, looked)).toEqual(['look'])

    const passed = structuredClone(looked)
    passed.round?.chain.push({ from: 'p-local', to: 'p-lin', declared: 'subpoena' })
    expect(bureaucracySoundEvents(looked, passed)).toEqual(['pass_on'])

    const over = bureaucracyFixture('gameOver').state
    expect(bureaucracySoundEvents(responding, over)).toEqual([
      'reveal',
      { event: 'take', delayMs: 350 },
      { event: 'sanction', delayMs: 350 },
    ])
  })
})
