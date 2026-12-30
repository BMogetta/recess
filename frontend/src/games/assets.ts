import type { GameAsset } from '@/lib/assets'
import { borderwatchAssets } from './borderwatch'
import { centralYardAssets } from './centralyard'
import { rootAccessAssets } from './rootaccess'
import { tictactoeAssets } from './tictactoe'

const GAME_ASSETS: Record<string, GameAsset[]> = {
  tictactoe: tictactoeAssets,
  rootaccess: rootAccessAssets,
  centralyard: centralYardAssets,
  borderwatch: borderwatchAssets,
}

export function getGameAssets(gameId: string): GameAsset[] {
  return GAME_ASSETS[gameId] ?? []
}
