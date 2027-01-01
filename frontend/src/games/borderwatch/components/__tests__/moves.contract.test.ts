import { describeMoveFixtures } from '@/games/__tests__/moveFixtures'
import fixtures from '../../../../../../services/game-server/games/borderwatch/testdata/moves.json' with {
  type: 'json',
}
import {
  ambushPayload,
  claimPayload,
  defectorPayload,
  drawPayload,
  passPayload,
  placePayload,
  redeployPayload,
  scoutPayload,
  scoutReturnPayload,
} from '../legality'

// The engine applies every payload in this file (TestMoveFixtures_EngineAppliesThem
// in the game's Go package); the renderer's builders must produce them exactly.
describeMoveFixtures('borderwatch', fixtures, {
  claimPayload,
  placePayload,
  scoutPayload,
  ambushPayload,
  redeployPayload,
  defectorPayload,
  passPayload,
  drawPayload,
  scoutReturnPayload,
})
