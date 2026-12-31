import type { QuickReactionKind } from '@/lib/schema-generated.zod'

/**
 * The preset reactions, in picker order, each with the emoji it shows. The
 * kinds are the enum of `defs/quick_reaction_kind.json`; labels live in the
 * locale files under `game.reactions.<kind>`.
 */
export const QUICK_REACTIONS: readonly { kind: QuickReactionKind; glyph: string }[] = [
  { kind: 'hello', glyph: '👋' },
  { kind: 'good_game', glyph: '🤝' },
  { kind: 'nice_move', glyph: '👏' },
  { kind: 'wow', glyph: '😮' },
  { kind: 'oops', glyph: '😅' },
  { kind: 'thanks', glyph: '🙏' },
]

export const REACTION_GLYPHS: Record<QuickReactionKind, string> = Object.fromEntries(
  QUICK_REACTIONS.map(r => [r.kind, r.glyph]),
) as Record<QuickReactionKind, string>

/** How long a reaction stays next to its sender's seat. */
export const REACTION_SHOW_MS = 4000

/** A reaction on screen: `id` changes with every send, so a repeat replays the pop. */
export interface ShownReaction {
  id: string
  kind: QuickReactionKind
}
