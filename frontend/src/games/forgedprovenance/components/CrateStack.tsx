import type { CSSProperties } from 'react'
import { Crate } from './Crate'
import styles from './CrateStack.module.css'
import type { Tile } from './types'

/** Edges drawn under the top crate at most; the count says the rest. */
const MAX_EDGES = 4

interface Props {
  /** Face-down crates. */
  count: number
  /** The owner's own view of the stack, bottom to top (empty for rivals). */
  own?: readonly Tile[]
  /** Crates revealed from this stack in the appraisal under way, in order. */
  revealed?: readonly Tile[]
  /** How many of `revealed` turned over in the last move (they flip in). */
  fresh?: number
}

/**
 * A dealer's stack on the auction floor: the top crate drawn over one edge
 * per further face-down crate, the count beside it, and the crates already
 * revealed this round face up next to it. An empty stack is a dashed
 * outline. Decorative: the seat or target that holds it says it in words.
 * @package
 */
export function CrateStack({ count, own = [], revealed = [], fresh = 0 }: Props) {
  const edges = Math.min(Math.max(count - 1, 0), MAX_EDGES)
  const top = own.length > 0 ? own[own.length - 1] : undefined
  return (
    <span className={styles.root} aria-hidden='true'>
      <span className={styles.pile} data-empty={count === 0 || undefined}>
        {count === 0 ? (
          <span className={styles.slot} />
        ) : (
          <>
            {Array.from({ length: edges }, (_, i) => (
              <span
                // biome-ignore lint/suspicious/noArrayIndexKey: edges are positional
                key={i}
                className={styles.edge}
                style={{ '--i': edges - i } as CSSProperties}
              />
            ))}
            <span className={styles.top}>
              <Crate state='sealed' peek={top} />
            </span>
          </>
        )}
        <span className={styles.count}>{count}</span>
      </span>
      {revealed.length > 0 && (
        <span className={styles.revealed}>
          {revealed.map((tile, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: reveals are positional and append only
            <span key={i} className={styles.open}>
              <Crate state={tile} fresh={i >= revealed.length - fresh} />
            </span>
          ))}
        </span>
      )}
    </span>
  )
}
