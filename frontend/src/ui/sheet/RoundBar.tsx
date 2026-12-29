import type { ReactNode } from 'react'
import { DiceTray, type TrayItem } from '@/ui/dice'
import { testId } from '@/utils/testId'
import styles from './Sheet.module.css'
import type { SheetPlayer } from './types'

interface RoundBarProps {
  /** The shared roll for this round; values null while the server rolls. */
  dice: TrayItem[]
  rollKey?: string | number
  /** Round counter, timer or any game-specific chip. */
  status?: ReactNode
  players: SheetPlayer[]
  /** Id of the local player, left out of the waiting count. */
  localPlayerId: string
  pendingCount: number
  /** The move is complete (from the game rules); Confirm stays disabled until then. */
  canConfirm: boolean
  /** The local player already confirmed this round. */
  confirmed?: boolean
  onUndo: () => void
  onConfirm: () => void
}

/**
 * Round flow for simultaneous play: the shared roll, Undo and Confirm for
 * this round's marks, and who is still choosing.
 */
export function RoundBar({
  dice,
  rollKey,
  status,
  players,
  localPlayerId,
  pendingCount,
  canConfirm,
  confirmed = false,
  onUndo,
  onConfirm,
}: RoundBarProps) {
  const others = players.filter(p => p.id !== localPlayerId)
  const waiting = others.filter(p => !p.ready).length

  return (
    <section className={styles.roundBar} aria-label='Round' {...testId('round-bar')}>
      <div className={styles.roundRoll}>
        <DiceTray items={dice} rollKey={rollKey} size='sm' label='Shared roll' />
      </div>
      <div className={styles.roundMeta}>
        {status && <div className={styles.roundStatus}>{status}</div>}
        <p className={styles.waiting} aria-live='polite' {...testId('round-waiting')}>
          {waiting === 0
            ? 'Everyone is ready'
            : `Waiting for ${waiting} ${waiting === 1 ? 'player' : 'players'}`}
        </p>
        <ul className={styles.readyChips} aria-label='Players'>
          {players.map(p => (
            <li key={p.id} className={styles.readyChip} data-ready={p.ready || undefined}>
              <span className={styles.readyDot} aria-hidden='true'>
                {p.ready ? '✓' : '…'}
              </span>
              {p.name}
              <span className={styles.srOnly}>{p.ready ? ', ready' : ', choosing'}</span>
            </li>
          ))}
        </ul>
      </div>
      <div className={styles.roundActions}>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={onUndo}
          disabled={pendingCount === 0 || confirmed}
          {...testId('round-undo')}
        >
          Undo
        </button>
        <button
          type='button'
          className='btn btn-primary btn-sm'
          onClick={onConfirm}
          disabled={!canConfirm || confirmed}
          {...testId('round-confirm')}
        >
          {confirmed ? 'Confirmed' : 'Confirm'}
        </button>
      </div>
    </section>
  )
}
