import i18n from 'i18next'
import { describe, expect, it } from 'vitest'
import { forgedProvenanceFixture } from '@/features/devtools/games-preview/forgedProvenanceFixtures'
import { calls } from '../ForgedProvenance'

const t = i18n.t.bind(i18n)
const name = (id: string) => id.replace('p-', '')

describe('Forged Provenance calls', () => {
  it('says every bid and pass of the round, keyed by round', () => {
    const { state } = forgedProvenanceFixture('myTurn')
    state.round = 3
    state.bids = [
      { player: 'p-ada', amount: 2 },
      { player: 'p-bot', amount: 0 },
    ]
    expect(calls(state, t, name)).toEqual([
      { key: '3:0', playerId: 'p-ada', name: 'ada', text: 'I bid 2' },
      { key: '3:1', playerId: 'p-bot', name: 'bot', text: 'Pass' },
    ])
  })
})
