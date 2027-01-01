import { describeMoveFixtures } from '@/games/__tests__/moveFixtures'
import fixtures from '../../../../../../services/game-server/games/tictactoe/testdata/moves.json' with {
  type: 'json',
}
import { cellPayload } from '../moves'

// The engine applies every payload in this file (TestMoveFixtures_EngineAppliesThem
// in the game's Go package); the renderer's builders must produce them exactly.
describeMoveFixtures('tictactoe', fixtures, {
  cellPayload,
})
