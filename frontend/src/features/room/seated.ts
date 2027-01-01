import type { RoomView } from '@/lib/api'

/**
 * Whether playerId holds a seat in the room. A player who surrendered the
 * running game and left it (`withdrawn`) keeps the seat row until the game
 * ends, but is no longer in the room: they see it as a spectator, so opening
 * the room again never puts them back into that game.
 */
export function isSeated(view: Pick<RoomView, 'players'>, playerId: string): boolean {
  return view.players.some(p => p.id === playerId && !p.withdrawn)
}
