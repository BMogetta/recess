import { describeMoveFixtures } from '@/games/__tests__/moveFixtures'
import fixtures from '../../../../../../services/game-server/games/forgedprovenance/testdata/moves.json' with {
  type: 'json',
}
import {
  addPayload,
  bidPayload,
  chooseStarterPayload,
  discardPayload,
  PASS_PAYLOAD,
  placePayload,
  revealPayload,
} from '../logic'

// The engine applies every payload in this file (TestMoveFixtures_EngineAppliesThem
// in the game's Go package); the renderer's builders must produce them exactly.
describeMoveFixtures('forgedprovenance', fixtures, {
  placePayload,
  addPayload,
  bidPayload,
  revealPayload,
  discardPayload,
  chooseStarterPayload,
  PASS_PAYLOAD: () => PASS_PAYLOAD,
})
