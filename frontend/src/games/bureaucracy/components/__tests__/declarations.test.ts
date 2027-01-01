import i18n from 'i18next'
import { describe, expect, it } from 'vitest'
import { bureaucracyFixture } from '@/features/devtools/games-preview/bureaucracyFixtures'
import { declarations } from '../Bureaucracy'

const t = i18n.t.bind(i18n)
const name = (id: string) => id.replace('p-', '')
const typeName = (type: string) => t(`bureaucracy.types.${type}`)

describe('Bureaucracy declarations', () => {
  it('says every pass and the verdict out loud, keyed by round', () => {
    const { state } = bureaucracyFixture('mid')
    const lines = declarations(state, t, name, name, typeName)
    expect(lines).toContainEqual({
      key: '14:0',
      playerId: 'p-ada',
      name: 'ada',
      text: "To lin: it's a Permit Freeze",
    })
    expect(lines).toContainEqual({
      key: '14:verdict',
      playerId: 'p-lin',
      name: 'lin',
      text: "Permit Freeze? It's true",
    })
  })

  it('says a false verdict and the passes of the round in play', () => {
    const { state } = bureaucracyFixture('myTurn')
    if (state.last_round) state.last_round.verdict = 'false'
    const lines = declarations(state, t, name, name, typeName)
    if (state.last_round) {
      expect(lines.find(l => l.key.endsWith('verdict'))?.text).toMatch(/It's false$/)
    }
    const round = state.round
    if (round) {
      expect(lines.filter(l => l.key.startsWith(`${round.number}:`))).toHaveLength(
        round.chain.length,
      )
    }
  })
})
