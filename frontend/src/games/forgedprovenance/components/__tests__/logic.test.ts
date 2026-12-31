import { describe, expect, it } from 'vitest'
import { forgedProvenanceFixture } from '@/features/devtools/games-preview/forgedProvenanceFixtures'
import {
  bidOf,
  clampBid,
  committedTile,
  countTiles,
  livePlayers,
  minBid,
  othersOf,
  revealedOf,
  revealsLeft,
  revealTargets,
  tableTotal,
} from '../logic'
import { forgedProvenanceSoundEvents } from '../sounds'

describe('Forged Provenance logic', () => {
  it('counts the table and the bid range', () => {
    const s = forgedProvenanceFixture('myTurn').state
    expect(tableTotal(s)).toBe(6)
    expect(minBid(s)).toBe(3)
    expect(clampBid(s, 99)).toBe(6)
    expect(clampBid(s, 1)).toBe(3)
    expect(clampBid(s, Number.NaN)).toBe(3)
    s.phase = 'placement'
    expect(minBid(s)).toBe(1)
  })

  it('reads the appraisal under way', () => {
    const s = forgedProvenanceFixture('opponentTurn').state
    expect(revealsLeft(s)).toBe(2)
    expect(revealedOf(s, 'p-ada')).toEqual(['relic'])
    // Every live rival of the appraiser with face-down crates, in seat order.
    expect(revealTargets(s)).toEqual(['p-lin', 'p-local', 'p-ada'])
    expect(tableTotal(s)).toBe(6)
  })

  it('reads players, bids and hands', () => {
    const s = forgedProvenanceFixture('myTurn').state
    expect(othersOf(s.players, 'p-bot')).toEqual(['p-lin', 'p-local', 'p-ada'])
    s.eliminated = ['p-lin']
    expect(livePlayers(s)).toEqual(['p-local', 'p-ada', 'p-bot'])
    expect(bidOf(s, 'p-ada')).toBe(2)
    expect(bidOf(s, 'p-bot')).toBe(0)
    expect(countTiles(['relic', 'forgery', 'relic'])).toEqual({ relic: 2, forgery: 1 })
    expect(committedTile({ action: 'place', tile: 'forgery' })).toBe('forgery')
    expect(committedTile({ action: 'place' })).toBeNull()
    expect(committedTile(undefined)).toBeNull()
  })

  it('derives sounds from public changes', () => {
    const bidding = forgedProvenanceFixture('myTurn').state
    const raised = structuredClone(bidding)
    raised.bids = [...raised.bids, { player: 'p-local', amount: 3 }]
    expect(forgedProvenanceSoundEvents(bidding, raised)).toEqual(['bid'])
    const appraisal = forgedProvenanceFixture('opponentTurn').state
    const more = structuredClone(appraisal)
    more.reveals = [...more.reveals, { owner: 'p-lin', tile: 'relic' }]
    expect(forgedProvenanceSoundEvents(appraisal, more)).toEqual(['reveal'])
    expect(forgedProvenanceSoundEvents(null, appraisal)).toEqual([])
  })
})
