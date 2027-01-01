import assert from 'node:assert/strict'
import { test } from 'node:test'
import { createPlayerResolver } from './player.js'
import { PLAYER_ID, PLAYER2_ID, SEED } from './test-helpers.js'

const OTHER = '33333333-3333-4333-8333-333333333333'

function resolver(env: NodeJS.ProcessEnv, seed: string | null = SEED) {
  return createPlayerResolver({
    env,
    seedPaths: ['/missing', '/seed'],
    readFile: path => {
      if (path !== '/seed' || seed === null) throw new Error('ENOENT')
      return seed
    },
  })
}

test('the default player is player1_id from the seed', () => {
  assert.equal(resolver({}).defaultPlayer(), PLAYER_ID)
})

test('RECESS_PLAYER_KEY and RECESS_PLAYER_ID override the default', () => {
  assert.equal(resolver({ RECESS_PLAYER_KEY: 'player2_id' }).defaultPlayer(), PLAYER2_ID)
  assert.equal(resolver({ RECESS_PLAYER_ID: OTHER }, null).defaultPlayer(), OTHER)
})

test('resolve takes a UUID, a seed key or its short form', () => {
  const r = resolver({})
  assert.equal(r.resolve(OTHER), OTHER)
  assert.equal(r.resolve('player2_id'), PLAYER2_ID)
  assert.equal(r.resolve('player2'), PLAYER2_ID)
  assert.throws(() => r.resolve('player1_username'), /no player "player1_username".*player1_id, player2_id/)
})

test('a missing or broken seed file says how to fix it', () => {
  assert.throws(() => resolver({}, null).defaultPlayer(), /No seed file at \/missing.*make seed-test/)
  assert.throws(() => resolver({}, '{"player1_').defaultPlayer(), /not valid JSON/)
  assert.throws(() => resolver({}, '[]').defaultPlayer(), /not a JSON object/)
})

test('the seed is read on every call, so a new seed needs no restart', () => {
  let seed: string | null = null
  const r = createPlayerResolver({ env: {}, seedPaths: ['/seed'], readFile: () => seed ?? assert.fail('ENOENT') })
  assert.throws(() => r.defaultPlayer())
  seed = SEED
  assert.equal(r.defaultPlayer(), PLAYER_ID)
})
