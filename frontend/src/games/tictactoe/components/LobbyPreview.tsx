import type { CSSProperties } from 'react'
import styles from './LobbyPreview.module.css'

/** A finished game: X wins on the diagonal. Empty strings are open cells. */
const BOARD = ['X', 'O', 'X', '', 'X', 'O', 'O', '', 'X'] as const

/** Played cells with their centers on the 300x300 board. */
const MARKS = BOARD.flatMap((mark, cell) =>
  mark ? [{ mark, cell, x: (cell % 3) * 100 + 50, y: Math.floor(cell / 3) * 100 + 50 }] : [],
)

/**
 * Lobby showcase vignette: a mini board mid-celebration. Decorative; the
 * lobby names the game next to it.
 * @package
 */
export function TicTacToeLobbyPreview({ variant = 'hero' }: { variant?: 'hero' | 'thumb' }) {
  return (
    <div className={styles.root} data-variant={variant}>
      <svg className={styles.board} viewBox='0 0 300 300' aria-hidden='true'>
        <g className={styles.grid}>
          <path d='M100 12 Q103 150 99 288' />
          <path d='M200 14 Q197 150 201 286' />
          <path d='M12 100 Q150 97 288 101' />
          <path d='M14 200 Q150 203 286 199' />
        </g>
        {MARKS.map(({ mark, cell, x, y }) => {
          const order = { '--i': cell } as CSSProperties
          return mark === 'X' ? (
            <g key={cell} className={styles.x} style={order}>
              <path d={`M${x - 24} ${y - 24} L${x + 24} ${y + 24}`} pathLength={1} />
              <path d={`M${x + 24} ${y - 24} L${x - 24} ${y + 24}`} pathLength={1} />
            </g>
          ) : (
            <circle
              key={cell}
              className={styles.o}
              style={order}
              cx={x}
              cy={y}
              r={25}
              pathLength={1}
            />
          )
        })}
        {variant === 'hero' && (
          <path className={styles.strike} d='M34 34 L266 266' pathLength={1} />
        )}
      </svg>
    </div>
  )
}
