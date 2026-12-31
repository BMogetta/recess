import { type CSSProperties, type ReactNode, useEffect, useState } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { useSettledCount } from '@/hooks/useSettledCount'
import { testId } from '@/utils/testId'
import { CARD_ART, suitColor } from './cardData'
import type { GoodName } from './types'
import styles from './YardToken.module.css'

/**
 * Yard pieces as data. A goods token is a chit cut to its good's shape, in
 * the good's suit hue, with its value; a bonus token is a notched ticket;
 * a Respect Seal is an inked rubber stamp once won and a dashed ring while
 * still to win. Goods differ by outline as well as hue, so they read in
 * every colour vision palette.
 */

/** Chit outline per good on a 24px grid. @package */
export const GOODS_TOKEN_SHAPES: Record<GoodName, string> = {
  GOOD_PHONE: 'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z',
  GOOD_PILLS: 'M8 4.5h8a7.5 7.5 0 0 1 0 15H8a7.5 7.5 0 0 1 0-15z',
  GOOD_SHIV: 'M12 1l11 11-11 11L1 12z',
  GOOD_CLOTHES: 'M12 1.5l9.1 5.25v10.5L12 22.5l-9.1-5.25V6.75z',
  GOOD_TEA: 'M12 2a10 10 0 1 1 0 20a10 10 0 1 1 0-20z',
  GOOD_CIGS: 'M8 2h8l6 6v8l-6 6H8l-6-6V8z',
}

const TICKET = 'M2.5 5h19v4.5a2.5 2.5 0 0 0 0 5V19h-19v-4.5a2.5 2.5 0 0 0 0-5z'
const STAR = 'M12 6.6l1.6 3.3 3.6.5-2.6 2.5.6 3.6-3.2-1.7-3.2 1.7.6-3.6-2.6-2.5 3.6-.5z'

interface SvgProps {
  kind: string
  fresh?: boolean
  style?: CSSProperties
  children: ReactNode
}

function TokenSvg({ kind, fresh = false, style, children }: SvgProps) {
  return (
    <svg
      className={styles.token}
      viewBox='0 0 24 24'
      data-kind={kind}
      data-fresh={fresh || undefined}
      style={style}
      aria-hidden='true'
      focusable='false'
    >
      {children}
    </svg>
  )
}

function Value({ value }: { value: string }) {
  return (
    <text className={styles.value} x='12' y='12.5' data-long={value.length > 1 || undefined}>
      {value}
    </text>
  )
}

/**
 * One goods token. Decorative: its row carries the values; `name` only
 * gives sighted players the good's name on hover.
 * @package
 */
export function GoodsToken({
  good,
  value,
  name,
  fresh,
}: {
  good: GoodName
  value: number
  name?: string
  fresh?: boolean
}) {
  return (
    <TokenSvg
      kind='good'
      fresh={fresh}
      style={{ '--yard-acc': suitColor(CARD_ART[good].suit) } as CSSProperties}
    >
      {name && <title>{name}</title>}
      <path className={styles.chit} d={GOODS_TOKEN_SHAPES[good]} />
      <Value value={String(value)} />
    </TokenSvg>
  )
}

/** One bonus token; its value is `?` while hidden. @package */
export function BonusToken({ value, fresh }: { value: string; fresh?: boolean }) {
  return (
    <TokenSvg kind='bonus' fresh={fresh}>
      <path className={styles.ticket} d={TICKET} />
      <Value value={value} />
    </TokenSvg>
  )
}

/** One Respect Seal slot. @package */
export function SealToken({ won, fresh }: { won: boolean; fresh?: boolean }) {
  return (
    <TokenSvg kind={won ? 'seal-won' : 'seal-open'} fresh={fresh}>
      <circle className={styles.sealRim} cx='12' cy='12' r='9.5' />
      <circle className={styles.sealRing} cx='12' cy='12' r='7' />
      {won && <path className={styles.sealStar} d={STAR} />}
    </TokenSvg>
  )
}

/**
 * When a fresh piece drops its flourish marker, in ms. An upper bound on the
 * CSS animation at any speed (it ends resting, so a late removal is unseen).
 */
const FRESH_MS = 900

interface SealTrackProps {
  count: number
  total: number
  /** Accessible name of the row, with the count. */
  label: string
  tid: string
}

/**
 * Respect Seals won, then the slots still to win. A seal just won is stamped
 * down, skipped when motion is reduced.
 * @package
 */
export function SealTrack({ count, total, label, tid }: SealTrackProps) {
  const reduced = useReducedMotionPreference()
  const settled = useSettledCount(count, FRESH_MS)
  return (
    <span className={styles.row} role='img' aria-label={label} {...testId(tid)}>
      {Array.from({ length: Math.max(count, total) }, (_, i) => (
        <SealToken
          // biome-ignore lint/suspicious/noArrayIndexKey: seals are positional slots
          key={i}
          won={i < count}
          fresh={!reduced && i >= settled && i < count}
        />
      ))}
    </span>
  )
}

interface EarnedProps {
  goods: readonly { good: GoodName; value: number; name?: string }[]
  /** Bonus token values, `?` while hidden. */
  bonus: readonly string[]
  /** Accessible name of the row: every token and its value. */
  label: string
}

/**
 * The tokens a seat earned this round: goods chits, then bonus tickets.
 * Both lists only grow during a round; a token just earned drops in, skipped
 * when motion is reduced. Hidden while there are none.
 * @package
 */
export function EarnedTokens({ goods, bonus, label }: EarnedProps) {
  const reduced = useReducedMotionPreference()
  const goodsSettled = useSettledCount(goods.length, FRESH_MS)
  const bonusSettled = useSettledCount(bonus.length, FRESH_MS)
  if (goods.length + bonus.length === 0) return null
  return (
    <span className={styles.row} role='img' aria-label={label}>
      {goods.map((g, i) => (
        <GoodsToken
          // biome-ignore lint/suspicious/noArrayIndexKey: earned tokens are append-only
          key={i}
          good={g.good}
          value={g.value}
          name={g.name}
          fresh={!reduced && i >= goodsSettled}
        />
      ))}
      {bonus.map((v, i) => (
        <BonusToken
          // biome-ignore lint/suspicious/noArrayIndexKey: earned tokens are append-only
          key={`b${i}`}
          value={v}
          fresh={!reduced && i >= bonusSettled}
        />
      ))}
    </span>
  )
}

/*
 * Supply pieces on the yard. A pile shows one piece on top of up to
 * SUPPLY_LAYERS edges, one per further token, so its height tracks the count
 * until it is deep; the exact count is in the row's text and name. An empty
 * pile is a dashed outline with a slash: it differs by outline and glyph, not
 * only by fading.
 */

/** Edges drawn under the top piece of a supply pile, at most. @package */
export const SUPPLY_LAYERS = 4

/** Vertical step between stacked edges, in grid units. */
const LAYER_STEP = 1.6

const EMPTY_SLASH = 'M7 17L17 7'

/** Edges under the top piece for a pile of `count`. @package */
export function supplyLayers(count: number): number {
  return Math.max(0, Math.min(count - 1, SUPPLY_LAYERS))
}

function PileSvg({
  kind,
  count,
  shape,
  value,
  style,
}: {
  kind: 'stack' | 'bonus-pile'
  count: number
  shape: string
  value: string
  style?: CSSProperties
}) {
  const empty = count === 0
  const layers = supplyLayers(count)
  return (
    <svg
      className={styles.pile}
      viewBox={`0 0 24 ${24 + SUPPLY_LAYERS * LAYER_STEP}`}
      data-kind={kind}
      data-empty={empty || undefined}
      style={style}
      aria-hidden='true'
      focusable='false'
    >
      {/* The bottom edge rests on the base line: a pile grows upward. */}
      <g transform={`translate(0 ${(SUPPLY_LAYERS - layers) * LAYER_STEP})`}>
        {Array.from({ length: layers }, (_, i) => (
          <path
            // biome-ignore lint/suspicious/noArrayIndexKey: edges are positional
            key={i}
            className={styles.pileEdge}
            d={shape}
            transform={`translate(0 ${(layers - i) * LAYER_STEP})`}
          />
        ))}
        <path className={styles.pileTop} d={shape} />
        {empty ? <path className={styles.pileSlash} d={EMPTY_SLASH} /> : <Value value={value} />}
      </g>
    </svg>
  )
}

/**
 * A goods token stack in the supply: the good's chit with the top value,
 * on one edge per further token. Decorative; its row is labelled.
 * @package
 */
export function GoodsStackPile({ good, values }: { good: GoodName; values: readonly number[] }) {
  return (
    <PileSvg
      kind='stack'
      count={values.length}
      shape={GOODS_TOKEN_SHAPES[good]}
      value={String(values[0] ?? '')}
      style={{ '--yard-acc': suitColor(CARD_ART[good].suit) } as CSSProperties}
    />
  )
}

/**
 * A face-down bonus pile: notched tickets showing `?`, like a hidden earned
 * bonus token, since their values vary inside a tier. The tier is in the
 * caption. Decorative; its row is labelled.
 * @package
 */
export function BonusPile({ count }: { count: number }) {
  return <PileSvg kind='bonus-pile' count={count} shape={TICKET} value='?' />
}

/** How the yard control token reads with and without a leader. @package */
export const YARD_CONTROL_STATES = {
  /** A solid inked medallion with a star badge. */
  leading: { badge: STAR },
  /** A dashed rim with an equals badge: nobody holds it yet. */
  tied: { badge: 'M9.6 10.8h4.8M9.6 13.2h4.8' },
} as const

/** When a leader change drops its flourish marker, in ms. */
const HANDOVER_MS = 900

/**
 * A positive stamp for HANDOVER_MS after each change of `value`, 0 otherwise
 * and on mount. A new change inside the window bumps the stamp and restarts
 * the window, so the yard control token flips again when it changes hands.
 */
function useChangeStamp(value: string | null, ms: number): number {
  const [shown, setShown] = useState(value)
  const [stamp, setStamp] = useState(0)
  const [active, setActive] = useState(false)
  if (shown !== value) {
    setShown(value)
    setStamp(n => n + 1)
    setActive(true)
  }
  useEffect(() => {
    if (!active) return
    const id = window.setTimeout(() => setActive(false), ms)
    return () => window.clearTimeout(id)
  }, [active, stamp, ms])
  return active ? stamp : 0
}

/**
 * The yard control token: a round medallion worth `points`. Inked solid with
 * a star badge while someone leads, a dashed rim with an equals badge while
 * tied. It flips when it changes hands, skipped when motion is reduced.
 * Decorative; its row is labelled.
 * @package
 */
export function YardControlToken({ points, leader }: { points: number; leader: string | null }) {
  const reduced = useReducedMotionPreference()
  const handover = useChangeStamp(leader, HANDOVER_MS)
  const state = leader ? 'leading' : 'tied'
  const flip = handover > 0 && !reduced
  return (
    <svg
      // A new key per handover restarts the flip animation.
      key={flip ? handover : 0}
      className={styles.control}
      viewBox='0 0 24 24'
      data-state={state}
      data-fresh={flip || undefined}
      aria-hidden='true'
      focusable='false'
    >
      <circle className={styles.controlRim} cx='12' cy='12' r='10.5' />
      <circle className={styles.controlRing} cx='12' cy='12' r='8' />
      <text className={styles.controlValue} x='12' y='12.5'>
        +{points}
      </text>
      <g transform='translate(19 5) scale(0.7) translate(-12 -12)'>
        <circle className={styles.controlBadge} cx='12' cy='12' r='5.5' />
        <path className={styles.controlGlyph} d={YARD_CONTROL_STATES[state].badge} />
      </g>
    </svg>
  )
}

interface PileTagProps {
  name: string
  count?: number
  /** Placement in the pile slot. */
  className?: string
}

/**
 * Caption under a table pile, written on a manila hang tag with its punched
 * hole. Decorative: the pile itself is labelled with its count.
 * @package
 */
export function PileTag({ name, count, className }: PileTagProps) {
  return (
    <span className={className ? `${styles.tag} ${className}` : styles.tag} aria-hidden='true'>
      <svg
        className={styles.tagShape}
        viewBox='0 0 100 20'
        preserveAspectRatio='none'
        aria-hidden='true'
      >
        <path d='M10 0h90v20H10L0 10z' />
      </svg>
      <span className={styles.tagHole} />
      <span className={styles.tagName}>{name}</span>
      {count !== undefined && <span className={styles.tagCount}>{count}</span>}
    </span>
  )
}
