import type { CSSProperties } from 'react'
import styles from './LobbyPreview.module.css'
import { ModuleCard } from './ModuleCard'
import { SupplyToken } from './SupplyToken'
import type { HandCard } from './types'

/** Tops of the system stacks built so far. */
const STACKS: { color: string; value: number }[] = [
  { color: 'RED', value: 3 },
  { color: 'BLUE', value: 2 },
  { color: 'GREEN', value: 4 },
  { color: 'YELLOW', value: 1 },
  { color: 'WHITE', value: 2 },
]

const COLORS = STACKS.map(s => s.color)

/** A teammate's hidden card that clues marked as a blue 3. */
const CLUED: HandCard['knowledge'] = {
  colors: ['BLUE'],
  values: [3],
  color_clues: ['BLUE'],
  value_clue: 3,
  touched: true,
}

const UNKNOWN: HandCard['knowledge'] = {
  colors: COLORS,
  values: [1, 2, 3, 4, 5],
  color_clues: [],
  value_clue: 0,
  touched: false,
}

const SCAN_TOKENS = 8
const SCAN_LEFT = 5

/**
 * Lobby showcase vignette: the team's cable systems on a blueprint, a hidden
 * card that clues have pinned down, and the scan tokens left. Decorative;
 * the lobby names the game next to it.
 * @package
 */
export function ContainmentProtocolLobbyPreview({
  variant = 'hero',
}: {
  variant?: 'hero' | 'thumb'
}) {
  const stacks = variant === 'hero' ? STACKS : STACKS.slice(0, 3)
  return (
    <div className={styles.root} data-variant={variant} aria-hidden='true'>
      <div className={styles.stacks}>
        {stacks.map((s, i) => (
          <span key={s.color} className={styles.slot} style={{ '--i': i } as CSSProperties}>
            <ModuleCard color={s.color} value={s.value} label='' />
          </span>
        ))}
      </div>
      {variant === 'hero' && (
        <div className={styles.hand}>
          <ModuleCard
            color=''
            value={0}
            knowledge={UNKNOWN}
            label=''
            size='sm'
            showKnowledge={false}
          />
          <ModuleCard
            color=''
            value={0}
            knowledge={CLUED}
            label=''
            size='sm'
            showKnowledge={false}
          />
          <ModuleCard
            color=''
            value={0}
            knowledge={UNKNOWN}
            label=''
            size='sm'
            showKnowledge={false}
          />
          <span className={styles.scan}>
            {Array.from({ length: SCAN_TOKENS }, (_, i) => (
              <SupplyToken
                // biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional
                key={i}
                kind={i < SCAN_LEFT ? 'scan-charged' : 'scan-spent'}
              />
            ))}
          </span>
        </div>
      )}
    </div>
  )
}
