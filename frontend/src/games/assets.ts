import type { GameAsset } from '@/lib/assets'
import { borderwatchAssets } from './borderwatch'
import { bureaucracyAssets } from './bureaucracy'
import { centralYardAssets } from './centralyard'
import { containmentProtocolAssets } from './containmentprotocol'
import { forgedProvenanceAssets } from './forgedprovenance'
import { rootAccessAssets } from './rootaccess'
import { tictactoeAssets } from './tictactoe'

const GAME_ASSETS: Record<string, GameAsset[]> = {
  tictactoe: tictactoeAssets,
  rootaccess: rootAccessAssets,
  centralyard: centralYardAssets,
  borderwatch: borderwatchAssets,
  containmentprotocol: containmentProtocolAssets,
  bureaucracy: bureaucracyAssets,
  forgedprovenance: forgedProvenanceAssets,
}

export function getGameAssets(gameId: string): GameAsset[] {
  return GAME_ASSETS[gameId] ?? []
}
