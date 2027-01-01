import { describeMoveFixtures } from '@/games/__tests__/moveFixtures'
import fixtures from '../../../../../../services/game-server/games/containmentprotocol/testdata/moves.json' with {
  type: 'json',
}
import { cluePayload, discardPayload, playPayload } from '../logic'

// The engine applies every payload in this file (TestMoveFixtures_EngineAppliesThem
// in the game's Go package); the renderer's builders must produce them exactly.
describeMoveFixtures('containmentprotocol', fixtures, {
  cluePayload,
  playPayload,
  discardPayload,
})
