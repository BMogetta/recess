import type { HTMLMotionProps, MotionProps } from 'motion/react'
import type { ReactNode } from 'react'

export type CardSize = 'sm' | 'md' | 'lg'

// ---------------------------------------------------------------------------
// Card
// ---------------------------------------------------------------------------

export interface CardProps {
  front: ReactNode
  back?: ReactNode
  faceDown?: boolean
  /** Face to start from on mount; the card flips to `faceDown` from there. */
  initialFaceDown?: boolean
  /** Rule-blocked: visible but not playable. */
  disabled?: boolean
  selected?: boolean
  size?: CardSize
  /**
   * Extra accessible text when face-up: read after the face text on a button,
   * or the image name of a static card. Face-down cards are always
   * "Face-down card".
   */
  label?: string
  /** Built-in hover lift. Containers that animate their own pose turn it off. */
  hoverLift?: boolean
  onFlip?: (faceDown: boolean) => void
  onClick?: () => void
  motionProps?: MotionProps
  /** Extra props for the interactive <button> (keyboard handlers, tabIndex, ...). */
  buttonProps?: Omit<HTMLMotionProps<'button'>, 'onClick' | 'type'>
}

// ---------------------------------------------------------------------------
// Entries shared by every zone
// ---------------------------------------------------------------------------

/**
 * One card in a hand or zone. `id` is the card's identity across zones: the
 * same id in a different zone on the next render makes the card fly there.
 */
export interface CardEntry<T> {
  id: string
  data: T
  faceDown?: boolean
  /** Rule-blocked (dimmed, not playable). */
  disabled?: boolean
  /** Extra accessible text when face-up (see `CardProps.label`). */
  label?: string
  /**
   * Move hint: outline and badge the card (a legal play while move hints
   * are on). Say the same in `label`, the badge is decorative.
   */
  hint?: boolean
  /** Anchor to fly in from when this card has no previous position. */
  enterFrom?: string
  /** Anchor to fly toward when this card leaves and does not reappear. */
  exitTo?: string
}

/** @deprecated use CardEntry; kept as an alias for older imports. */
export type CardZoneEntry<T> = CardEntry<T>

// ---------------------------------------------------------------------------
// CardHand
// ---------------------------------------------------------------------------

export interface CardHandProps<T> {
  cards: CardEntry<T>[]
  renderCard: (data: T, entry: CardEntry<T>) => ReactNode
  renderBack?: (entry: CardEntry<T>) => ReactNode
  /** Accessible name of the hand. */
  label?: string
  size?: CardSize
  /** Maximum total fan rotation in degrees. */
  spreadAngle?: number
  /** How far the outer cards of the fan drop, in px per squared step from the middle. */
  arc?: number
  selectedId?: string | null
  /**
   * Multi-select: these cards render selected (lifted, aria-pressed). Each
   * activation calls `onSelect` with the card, and Escape calls it with null,
   * so the game keeps the set.
   */
  selectedIds?: readonly string[]
  /**
   * Called when a card is activated (click, Enter, Space). With `onSelect`
   * the first activation selects and activating the selected card plays it.
   * Without `onSelect`, activation plays directly.
   */
  onSelect?: (entry: CardEntry<T> | null) => void
  /** Return false to decline a dropped card (it springs back to the hand). */
  onPlay?: (entry: CardEntry<T>, target?: string) => unknown
  /** Allow dragging cards onto a drop zone (a CardZone with `acceptDrop`). */
  dragToPlay?: boolean
  /** Hand does not respond to input (for example, not your turn). */
  inactive?: boolean
  /** Registers the hand as an anchor (for example "hand:me"). */
  anchorName?: string
  /** Default anchor for new cards (for example "deck"). */
  enterFrom?: string
  /** Default anchor for cards that leave and do not reappear. */
  exitTo?: string
  /** Wraps each card, for tooltips or game-specific chrome. */
  decorate?: (entry: CardEntry<T>, card: ReactNode) => ReactNode
  /** Small caption under a card (for example "must play"). */
  renderCaption?: (entry: CardEntry<T>) => ReactNode
  emptyLabel?: ReactNode
  /**
   * Lets the player reorder the hand: drag a card along the hand, or press
   * Alt + Left / Right on a focused card. Called with the card id and its
   * new display index; the game reorders `cards` (see `useHandOrder`).
   * Works on the opponent's turn too (the cards stay focusable), and the
   * moved card keeps focus. A drag released away from the hand (a missed
   * play) springs back instead.
   */
  onReorder?: (id: string, toIndex: number) => void
  /** Text announced after a move ("Moved to position 2 of 5"). */
  movedLabel?: (position: number, count: number) => string
  /** How to reorder, given to screen readers as the hand's description. */
  reorderHint?: string
  /** Small controls pinned to the hand's top corner (a sort menu). */
  toolbar?: ReactNode
}

// ---------------------------------------------------------------------------
// OpponentHand
// ---------------------------------------------------------------------------

export interface OpponentHandProps {
  count: number
  /** Anchor name; also the id prefix of the hidden cards. */
  anchorName: string
  label?: string
  size?: CardSize
  enterFrom?: string
  exitTo?: string
  renderBack?: () => ReactNode
}

// ---------------------------------------------------------------------------
// CardPile
// ---------------------------------------------------------------------------

export interface CardPileProps<T> {
  count: number
  faceDown?: boolean
  topCard?: T
  renderCard?: (card: T) => ReactNode
  renderBack?: () => ReactNode
  onDraw?: () => void
  /** Registers the pile as an anchor (for example "deck"). */
  anchorName?: string
  label?: string
  size?: CardSize
}

// ---------------------------------------------------------------------------
// CardZone
// ---------------------------------------------------------------------------

export type CardZoneLayout = 'pile' | 'spread' | 'stack' | 'row'

export interface CardZoneProps<T> {
  cards: CardEntry<T>[]
  renderCard: (data: T, entry: CardEntry<T>) => ReactNode
  renderBack?: (entry: CardEntry<T>) => ReactNode
  layout?: CardZoneLayout
  label?: string
  size?: CardSize
  /** Registers the zone as an anchor and drop target name. */
  anchorName?: string
  enterFrom?: string
  exitTo?: string
  /** Cards rendered for the pile layout; older cards are summarised by the count. */
  maxVisible?: number
  /** Accept cards dragged from a hand with `dragToPlay`. */
  acceptDrop?: boolean
  /** Makes cards clickable, for example to take a card back off the board. */
  onCardClick?: (entry: CardEntry<T>) => void
  /** Shown when the zone is empty. */
  emptyLabel?: ReactNode
  /** Show a count badge (pile layout). */
  showCount?: boolean
  className?: string
}
