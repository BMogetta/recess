import type { PlayerStats } from '@/lib/schema-generated.zod'

/**
 * The profile header's win rate, over decided games only (wins, losses,
 * draws, forfeits): solo runs and cooperative games count as games played
 * but are neither won nor lost, so they leave it alone.
 */
export function formatWinRate(
  stats: Pick<PlayerStats, 'wins' | 'losses' | 'draws' | 'forfeits'>,
): string {
  const decided = stats.wins + stats.losses + stats.draws + stats.forfeits
  return decided > 0 ? `${Math.round((stats.wins / decided) * 100)}%` : '—'
}
