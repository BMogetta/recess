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
