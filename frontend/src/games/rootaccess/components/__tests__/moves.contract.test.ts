import { describeMoveFixtures } from '@/games/__tests__/moveFixtures'
import fixtures from '../../../../../../services/game-server/games/rootaccess/testdata/moves.json' with {
  type: 'json',
}
import { debuggerResolvePayload, playCardPayload } from '../moves'

// The engine applies every payload in this file (TestMoveFixtures_EngineAppliesThem
// in the game's Go package); the renderer's builders must produce them exactly.
describeMoveFixtures('rootaccess', fixtures, {
  playCardPayload,
  debuggerResolvePayload,
})
