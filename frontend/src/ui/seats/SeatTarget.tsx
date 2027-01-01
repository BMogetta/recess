import { createContext, type ReactNode, useContext, useRef } from 'react'
import { type HintKind, HintMarker, hintTargetClass } from '@/ui/hints'
import { Icon, type IconName } from '@/ui/icons'
import { Popover, type PopoverCloseReason } from '@/ui/popover'
import { testId } from '@/utils/testId'
import styles from './SeatTarget.module.css'

/** Why a seat cannot be picked; each reason has its own glyph. */
export type SeatBlock = 'protected' | 'out'

const BLOCK_GLYPHS: Record<SeatBlock, IconName> = {
  protected: 'shield-check',
  out: 'block',
}

/** How one seat takes part in the pick under way. */
export type SeatTargetOption =
  | {
      /** The seat can be picked. */
      available: true
      /** The action in words, the button's name ("Sniff sentinel"). */
      label: string
      /** A move hint on this target (the seat gets the hint badge too). */
      hint?: HintKind
    }
  | {
      available: false
      /** Why not, in words ("sentinel: protected"). */
      label: string
      reason: SeatBlock
    }

/** A follow-up choice that opens anchored to the picked seat. */
export interface SeatFollowUp {
  /** Name of the popover ("Guess sentinel's card"). */
  label: string
  content: ReactNode
  onClose: (reason: PopoverCloseReason) => void
}

export interface SeatTargeting {
  /** Seats in the pick, by player id. Seats left out are not part of it. */
  seats: Readonly<Record<string, SeatTargetOption>>
  selected: string | null
  onPick: (playerId: string) => void
  /** Shown beside the selected seat while set. */
  followUp?: SeatFollowUp | null
}

const SeatTargetingContext = createContext<SeatTargeting | null>(null)

/**
 * Provides the pick under way (or null for none) to every `SeatTarget` below
 * it, so the game decides the rules and the seats only draw them.
 */
export const SeatTargetingProvider = SeatTargetingContext.Provider

interface Props {
  playerId: string
  /** The seat's plate: avatar, name and counters. */
  children: ReactNode
  className?: string
}

/**
 * Wraps a seat's plate so a player is picked where they sit. While a pick is
 * under way, a seat that can be picked is covered by a button named after
 * the action ("Sniff sentinel"), with the dashed target outline and a
 * crosshair badge; the selected one is pressed (`aria-pressed`). A seat that
 * cannot be picked is dimmed with a glyph that says why (a shield for
 * protected, a barred circle for out) and a disabled button that says it in
 * words. Tab reaches every pickable seat. A follow-up choice (a Ping guess)
 * opens in a popover anchored to the selected seat.
 */
export function SeatTarget({ playerId, children, className }: Props) {
  const targeting = useContext(SeatTargetingContext)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const option = targeting?.seats[playerId]
  const root = className ? `${styles.seat} ${className}` : styles.seat
  if (!targeting || !option) return <div className={root}>{children}</div>

  if (!option.available) {
    return (
      <div className={root} data-seat-target='blocked'>
        {children}
        <button
          type='button'
          className={styles.blocked}
          disabled={true}
          aria-label={option.label}
          {...testId(`seat-target-${playerId}`)}
        >
          <span className={styles.badge} data-reason={option.reason} aria-hidden='true'>
            <Icon name={BLOCK_GLYPHS[option.reason]} size='sm' />
          </span>
        </button>
      </div>
    )
  }

  const selected = targeting.selected === playerId
  const followUp = selected ? targeting.followUp : null
  return (
    <div className={root} data-seat-target={selected ? 'selected' : 'open'}>
      {children}
      <button
        ref={buttonRef}
        type='button'
        className={`${styles.target} ${hintTargetClass}`}
        aria-pressed={selected}
        aria-label={option.label}
        onClick={() => targeting.onPick(playerId)}
        {...testId(`seat-target-${playerId}`)}
      >
        <span className={styles.badge} data-selected={selected || undefined} aria-hidden='true'>
          <Icon name={selected ? 'check' : 'target'} size='sm' />
        </span>
        {option.hint && <HintMarker kind={option.hint} />}
      </button>
      {followUp && (
        <Popover
          open={true}
          anchor={buttonRef}
          placement='bottom-start'
          aria-label={followUp.label}
          onClose={followUp.onClose}
          closeOnFocusOut={false}
          testId='seat-follow-up'
        >
          {followUp.content}
        </Popover>
      )}
    </div>
  )
}
