import { describe, expect, it } from 'vitest'

/**
 * One move payload a renderer sends, as kept next to the game's engine in
 * `services/game-server/games/<game>/testdata/moves.json`. The engine test
 * applies every payload there (arena.CheckMoveFixtures); this side requires
 * the renderer's builder to produce it exactly. A field renamed on either
 * side fails one of the two suites.
 */
export interface MoveFixture {
  builder: string
  args: unknown[]
  payload: Record<string, unknown>
}

// biome-ignore lint/suspicious/noExplicitAny: builders take the fixture's JSON arguments.
type Builder = (...args: any[]) => unknown

/**
 * Checks every fixture against the builder it names, and that every builder
 * in `builders` has at least one fixture. A new builder must be added to the
 * game's contract test to be covered.
 */
export function describeMoveFixtures(
  game: string,
  fixtures: readonly MoveFixture[],
  builders: Record<string, Builder>,
) {
  describe(`${game} move payloads`, () => {
    it.each(
      fixtures.map(f => [`${f.builder}(${JSON.stringify(f.args).slice(1, -1)})`, f] as const),
    )('%s builds the engine fixture', (_name, f) => {
      const build = builders[f.builder]
      expect(build, `no builder named ${f.builder}`).toBeTypeOf('function')
      expect(build?.(...f.args)).toStrictEqual(f.payload)
    })

    it('has a fixture for every builder', () => {
      const covered = new Set(fixtures.map(f => f.builder))
      expect(Object.keys(builders).filter(b => !covered.has(b))).toEqual([])
    })
  })
}
