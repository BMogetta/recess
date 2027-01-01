import {
  type SimultaneousCommitEvent,
  type SimultaneousPhase,
  simultaneousCommitEventSchema,
  simultaneousPhaseSchema,
} from '@/lib/schema-generated.zod'

/**
 * Narrows the `phase` field of a move_applied / game_over payload or of the
 * session response to a SimultaneousPhase, or null when the session is not
 * in a simultaneous phase or the field does not have the expected shape.
 * Extra fields are dropped, so a newer server never breaks an older client.
 */
export function asSimultaneousPhase(value: unknown): SimultaneousPhase | null {
  if (value == null) return null
  const parsed = simultaneousPhaseSchema.safeParse(value)
  return parsed.success ? parsed.data : null
}

/** Narrows a simultaneous_commit WS payload, or null when malformed. */
export function asSimultaneousCommit(value: unknown): SimultaneousCommitEvent | null {
  const parsed = simultaneousCommitEventSchema.safeParse(value)
  return parsed.success ? parsed.data : null
}

/**
 * The phase after a simultaneous_commit event: the event's lists, keeping
 * the caller's own move when the cache holds it for the same phase (the
 * event never carries a move).
 */
export function mergeCommit(
  cached: SimultaneousPhase | null | undefined,
  next: SimultaneousPhase,
): SimultaneousPhase {
  if (cached?.own_move && cached.phase_id === next.phase_id) {
    return { ...next, own_move: cached.own_move }
  }
  return next
}

/**
 * The phase of a move_applied, keeping the player's own committed move from
 * the cache while the new phase still lists them as committed: a withdrawal
 * moves the phase on and carries the other commits over, but the event never
 * carries a move.
 */
export function keepOwnMove(
  cached: SimultaneousPhase | null | undefined,
  next: SimultaneousPhase | null,
  playerId: string | undefined,
): SimultaneousPhase | null {
  if (!next || !playerId || !cached?.own_move || !next.committed.includes(playerId)) return next
  return { ...next, own_move: cached.own_move }
}

/**
 * The phase after the local player's own commit was accepted: they move
 * from pending to committed and their move is kept, as GET /sessions/{id}
 * would return it.
 */
export function withOwnCommit(
  phase: SimultaneousPhase,
  playerId: string,
  move: Record<string, unknown>,
): SimultaneousPhase {
  if (!phase.pending.includes(playerId)) return phase
  return {
    ...phase,
    pending: phase.pending.filter(p => p !== playerId),
    committed: phase.players.filter(p => p === playerId || phase.committed.includes(p)),
    own_move: move,
  }
}
