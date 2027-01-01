import { describeMoveFixtures } from '@/games/__tests__/moveFixtures'
import fixtures from '../../../../../../services/game-server/games/bureaucracy/testdata/moves.json' with {
  type: 'json',
}
import { judgePayload, LOOK_PAYLOAD, offerPayload, passOnPayload } from '../logic'

// The engine applies every payload in this file (TestMoveFixtures_EngineAppliesThem
// in the game's Go package); the renderer's builders must produce them exactly.
describeMoveFixtures('bureaucracy', fixtures, {
  offerPayload,
  passOnPayload,
  judgePayload,
  LOOK_PAYLOAD: () => LOOK_PAYLOAD,
})
