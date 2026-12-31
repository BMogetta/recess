import type { TFunction } from 'i18next'
import { GAME_TEAM_RATINGS } from '@/games/registry'

/** Shared result of a cooperative game (game_over `result.team`). */
export interface TeamResult {
  outcome: 'victory' | 'defeat' | 'completed'
  score: number
  max_score: number
}

/** Narrows an untyped payload field to a TeamResult, or null. */
export function asTeamResult(value: unknown): TeamResult | null {
  if (!value || typeof value !== 'object') return null
  const v = value as Record<string, unknown>
  if (
    (v.outcome === 'victory' || v.outcome === 'defeat' || v.outcome === 'completed') &&
    typeof v.score === 'number' &&
    typeof v.max_score === 'number'
  ) {
    return { outcome: v.outcome, score: v.score, max_score: v.max_score }
  }
  return null
}

/**
 * Localized title of a team outcome ("Team victory", ...). A solo run has no
 * team, so it reads "Victory", "Defeat" or "Run complete".
 */
export function teamOutcomeLabel(t: TFunction, team: TeamResult, solo = false): string {
  return t(solo ? `game.solo.${team.outcome}` : `game.team.${team.outcome}`)
}

/** Localized rating label for a team score, when the game defines one. */
export function teamRatingLabel(t: TFunction, gameId: string, team: TeamResult): string | null {
  const rating = GAME_TEAM_RATINGS[gameId]
  return rating ? t(rating(team.score, team.max_score)) : null
}

/** One-line summary for status regions: "Team victory: 25/25 (Perfect ...)". */
export function teamSummary(t: TFunction, gameId: string, team: TeamResult, solo = false): string {
  const rating = teamRatingLabel(t, gameId, team)
  const base = t('game.team.summary', {
    outcome: teamOutcomeLabel(t, team, solo),
    score: team.score,
    max: team.max_score,
  })
  return rating ? `${base} (${rating})` : base
}
