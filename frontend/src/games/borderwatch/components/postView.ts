import { isContested } from './legality'
import type { Post } from './types'

/** Who holds or may take a post, seen from the bottom player. @package */
export type PostSide = 'self' | 'opp'

/**
 * Everything the post drawing needs, resolved from the server post. The
 * Watchtower renders from this record only and exposes each field as a data
 * attribute, so per-post variation lives in CSS, never in per-post rules.
 * @package
 */
export interface PostView {
  /** 1-based post number. */
  n: number
  control: 'contested' | PostSide
  /** Side that may claim the post now, if any (contested posts only). */
  claim: PostSide | null
  /** Whether either side has a card on it. */
  occupied: boolean
  blizzard: boolean
  trench: boolean
}

/** @package */
export function postView(post: Post, index: number, self: string, opponent: string): PostView {
  const contested = isContested(post)
  const side = (id: string): PostSide | null =>
    id === self ? 'self' : id === opponent ? 'opp' : null
  return {
    n: index + 1,
    control: contested ? 'contested' : (side(post.owner) ?? 'contested'),
    claim: contested && post.claimable_by ? side(post.claimable_by) : null,
    occupied: Object.values(post.sides).some(s => s.cards.length > 0),
    blizzard: post.blizzard,
    trench: post.trench,
  }
}

/** Data attributes the drawing root carries. @package */
export function postDataAttrs(v: PostView) {
  return {
    'data-control': v.control,
    'data-claim': v.claim ?? undefined,
    'data-occupied': v.occupied || undefined,
    'data-blizzard': v.blizzard || undefined,
    'data-trench': v.trench || undefined,
  }
}
