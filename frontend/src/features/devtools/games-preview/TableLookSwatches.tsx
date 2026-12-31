import { GAME_CARD_GALLERIES } from '@/games/registry'
import { testId } from '@/utils/testId'
import styles from './TableLook.module.css'

/** Table look switches read by the games preview (#623, dev only). */
export const LOOK_ROOMS = ['plain', 'texture'] as const
export type LookRoom = (typeof LOOK_ROOMS)[number]
export const LOOK_TABLES = ['theme', 'game'] as const
export type LookTable = (typeof LOOK_TABLES)[number]
export const LOOK_TOGGLES = ['on'] as const
export type LookToggle = (typeof LOOK_TOGGLES)[number]

export interface TableLookSelection {
  room?: LookRoom
  table?: LookTable
  light?: LookToggle
  tilt?: LookToggle
}

/** Data attributes for the preview root; absent switches add nothing. */
export function tableLookAttrs(look: TableLookSelection, material: string | null) {
  return {
    'data-room': look.room,
    'data-table': look.table,
    'data-light': look.light === 'on' ? '' : undefined,
    'data-tilt': look.tilt === 'on' ? '' : undefined,
    'data-material': material ?? undefined,
  }
}

export const tableLookClass = styles.root

const SWATCHES = [
  { game: 'borderwatch', name: 'Borderwatch', material: 'Old frontier map' },
  { game: 'centralyard', name: 'Central Yard', material: 'Prison-yard concrete' },
  {
    game: 'containmentprotocol',
    name: 'Containment Protocol',
    material: 'Technical blueprint',
  },
  { game: 'rootaccess', name: 'Root Access', material: 'Terminal screen' },
  { game: 'tictactoe', name: 'TicTacToe', material: 'Ruled school slate' },
] as const

/**
 * One static felt per game in that game's material, lit and railed like the
 * room variant, with three of its cards lying on it.
 */
export function TableLookSwatches() {
  return (
    <div className={styles.swatches} {...testId('preview-swatches')}>
      {SWATCHES.map(({ game, name, material }) => {
        const Gallery = GAME_CARD_GALLERIES[game]
        return (
          <figure key={game} className={styles.swatchFigure}>
            <div className={styles.swatch} data-material={game} {...testId(`swatch-${game}`)}>
              {Gallery ? <Gallery /> : <ChalkGrid />}
            </div>
            <figcaption className={styles.swatchCaption}>
              <strong>{name}</strong>: {material}
            </figcaption>
          </figure>
        )
      })}
    </div>
  )
}

const CHALK = ['X', '', 'O', '', 'X', '', 'O', '', '']

function ChalkGrid() {
  return (
    <div className={styles.chalkGrid} role='img' aria-label='TicTacToe marks in chalk'>
      {CHALK.map((mark, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: fixed static cells
        <span key={i} className={styles.chalkCell}>
          {mark}
        </span>
      ))}
    </div>
  )
}
