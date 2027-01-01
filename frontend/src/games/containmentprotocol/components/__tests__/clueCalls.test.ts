import i18n from 'i18next'
import { describe, expect, it } from 'vitest'
import { protocolFixture } from '@/features/devtools/games-preview/protocolFixtures'
import { clueCalls } from '../ContainmentProtocol'

const t = i18n.t.bind(i18n)
const name = (id: string) => id.replace('p-', '')

describe('Containment Protocol clue calls', () => {
  it('says every clue by its giver, keyed by turn', () => {
    const { state } = protocolFixture('mid')
    const clue = {
      touched: [1],
      newly_touched: [1],
      chop: -1,
      stacks: {},
    }
    state.clue_log = [
      {
        ...clue,
        turn: 4,
        giver: 'p-ada',
        target: 'p-local',
        kind: 'color',
        color: 'RED',
        value: 0,
      },
      { ...clue, turn: 5, giver: 'p-local', target: 'p-ada', kind: 'value', color: '', value: 3 },
    ]
    const colorName = (c: string) => t(`containmentprotocol.colors.${c}`)
    const you = (id: string) => (id === 'p-local' ? 'you' : name(id))
    expect(clueCalls(state, t, name, you, colorName).map(l => [l.key, l.playerId, l.text])).toEqual(
      [
        ['4', 'p-ada', 'Scan you: Red'],
        ['5', 'p-local', 'Scan ada: 3'],
      ],
    )
  })
})
