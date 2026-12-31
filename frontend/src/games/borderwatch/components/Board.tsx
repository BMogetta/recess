import { type CSSProperties, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type CardEntry, TableCard } from '@/ui/cards'
import { HintMarker, hintTargetClass } from '@/ui/hints'
import { testId } from '@/utils/testId'
import styles from './Board.module.css'
import { CardFace, useCardName } from './CardFace'
import { isContested, sideOf } from './legality'
import { type PostView, postView } from './postView'
import type { BorderwatchState, Post, Side } from './types'
import { sideKey } from './useCardIds'
import { type PostCapture, Watchtower } from './Watchtower'

/** A clickable affordance offered by the current targeting step. @package */
export interface Affordance {
  label: string
  onClick: () => void
}

/** @package */
export interface BoardInteraction {
  /** The bottom player's side of a post as a target (placing or moving a card). */
  sideTarget?: (post: number) => Affordance | null
  /** The post marker as a target (terrain cards). */
  markerTarget?: (post: number) => Affordance | null
  /** A card already on a side as a target (maneuvers). */
  cardTarget?: (post: number, owner: 'self' | 'opp', card: string) => Affordance | null
  /** The board card a maneuver already picked, while its destination is chosen. */
  picked?: { post: number; owner: 'self' | 'opp'; card: string }
  /** Claim button for a post, or null when it cannot be claimed now. */
  claim?: (post: number) => Affordance | null
  /** Move hints on: every offered target and claim is outlined and badged. */
  hints?: boolean
}

interface Props {
  state: BorderwatchState
  /** Player shown at the bottom (the local player, or seat 2 for spectators). */
  self: string
  opponent: string
  /** "Your side" or "{name}'s side". */
  selfName: string
  opponentName: string
  /** Whether the bottom player is the viewer, for wording ("you" vs a name). */
  selfIsViewer: boolean
  getUsername: (id: string) => string
  interaction: BoardInteraction
  /** Stable card ids per post side (`sideKey`), so played cards fly in. */
  cardIds: Record<string, CardEntry<string>[]>
  /** Capture animation state per post index; absent posts are at rest. */
  captures?: ReadonlyMap<number, PostCapture>
}

/**
 * The nine Border Posts with both players' sides, at a fixed natural size
 * (the BoardStage around it scales it to fit and zooms it). Cards on a side
 * cascade: the newest fully visible, each older one showing its corner
 * index. Hovering or focusing a side fans its cards open over the marker.
 *
 * @package
 */
export function Board({
  state,
  self,
  opponent,
  selfName,
  opponentName,
  selfIsViewer,
  getUsername,
  interaction,
  cardIds,
  captures,
}: Props) {
  const { t } = useTranslation()
  const describeSide = useSideDescription()
  // Sides reserve room for the largest capacity on the board (4 with a
  // Trench), so every marker stays on one line.
  const slots = Math.max(3, ...state.posts.map(p => p.capacity))

  function statusText(post: Post): string {
    if (isContested(post)) return t('borderwatch.post.contested')
    if (post.owner === self && selfIsViewer) return t('borderwatch.post.securedByYou')
    return t('borderwatch.post.securedBy', { name: getUsername(post.owner) })
  }

  // Who meets the claim conditions. No "now": claim_by is set in every
  // phase, while a claim is only on offer at the start of that player's turn
  // (the claim button then says "now").
  function claimableText(side: 'self' | 'opp'): string {
    if (side === 'self' && selfIsViewer) return t('borderwatch.post.claimableByYou')
    return t('borderwatch.post.claimableBy', {
      name: getUsername(side === 'self' ? self : opponent),
    })
  }

  return (
    // The BoardStage around the board names it; no second landmark here.
    <div className={styles.boardWrap}>
      <div
        className={styles.board}
        style={{ '--bw-slots': slots } as CSSProperties}
        {...testId('bw-board')}
      >
        {state.posts.map((post, i) => {
          const terrain = [
            post.blizzard ? t('borderwatch.orders.blizzard') : null,
            post.trench ? t('borderwatch.orders.trench') : null,
          ].filter(Boolean)
          const claim = interaction.claim?.(i) ?? null
          const view = postView(post, i, self, opponent)
          const status = [
            t('borderwatch.post.label', { n: i + 1, status: statusText(post) }),
            claim ? t('borderwatch.post.claimable') : view.claim ? claimableText(view.claim) : '',
          ]
            .filter(Boolean)
            .join(' ')
          const label = [
            status,
            terrain.length > 0 ? t('borderwatch.post.terrain', { list: terrain.join(', ') }) : '',
            `${selfName}: ${describeSide(post, sideOf(post, self))}.`,
            `${opponentName}: ${describeSide(post, sideOf(post, opponent))}.`,
          ]
            .filter(Boolean)
            .join(' ')
          const owner = post.owner === '' ? undefined : post.owner === self ? 'self' : 'opp'
          return (
            // biome-ignore lint/a11y/useSemanticElements: a fieldset would add form chrome to a board column
            <div
              // biome-ignore lint/suspicious/noArrayIndexKey: posts are fixed positions
              key={i}
              className={styles.post}
              data-owner={owner}
              data-claimable={claim ? true : undefined}
              role='group'
              aria-label={label}
              {...testId(`bw-post-${i}`)}
            >
              <SideView
                post={post}
                index={i}
                side={sideOf(post, opponent)}
                entries={cardIds[sideKey(i, opponent)] ?? []}
                position='opp'
                name={opponentName}
                interaction={interaction}
              />
              <Marker
                post={post}
                index={i}
                owner={owner}
                status={status}
                view={view}
                capture={captures?.get(i)}
                target={interaction.markerTarget?.(i) ?? null}
                claim={claim}
                hint={interaction.hints ?? false}
              />
              <SideView
                post={post}
                index={i}
                side={sideOf(post, self)}
                entries={cardIds[sideKey(i, self)] ?? []}
                position='self'
                name={selfName}
                interaction={interaction}
              />
            </div>
          )
        })}
      </div>
    </div>
  )
}

/** "Crimson 5, Crimson 6, Royal Phalanx potential 24", or "empty". */
function useSideDescription() {
  const { t } = useTranslation()
  const cardName = useCardName()
  return (post: Post, side: Side): string => {
    if (side.cards.length === 0) return t('borderwatch.side.empty', { capacity: post.capacity })
    const cards = side.cards.map(cardName).join(', ')
    return `${cards}, ${formationText(t, side)}`
  }
}

function formationText(t: ReturnType<typeof useTranslation>['t'], side: Side): string {
  if (side.formation.tier === '') return t('borderwatch.formation.none')
  return t('borderwatch.formationLabel', {
    tier: t(`borderwatch.tiers.${side.formation.tier}`),
    state: side.complete
      ? t('borderwatch.formation.complete')
      : t('borderwatch.formation.potential'),
    sum: side.formation.sum,
  })
}

interface SideProps {
  post: Post
  index: number
  side: Side
  /** The side's cards with stable ids, oldest first (same order as side.cards). */
  entries: CardEntry<string>[]
  position: 'self' | 'opp'
  name: string
  interaction: BoardInteraction
}

function SideView({ post, index, side, entries, position, name, interaction }: SideProps) {
  const { t } = useTranslation()
  const describeSide = useSideDescription()
  const sideTarget = position === 'self' ? (interaction.sideTarget?.(index) ?? null) : null
  const hinted = interaction.hints ?? false
  const tid = `bw-side-${index}-${position === 'self' ? 'me' : 'opp'}`
  const count = side.cards.length

  const hint =
    count > 0 ? (
      <span
        className={styles.formation}
        data-complete={side.complete || undefined}
        data-none={side.formation.tier === '' || undefined}
        aria-hidden='true'
        {...testId(`${tid}-formation`)}
      >
        {side.formation.tier === '' ? (
          t('borderwatch.formation.noneShort')
        ) : (
          <>
            <span className={styles.tierName}>{t(`borderwatch.tiers.${side.formation.tier}`)}</span>{' '}
            <span className={styles.tierSum}>{side.formation.sum}</span>
          </>
        )}
      </span>
    ) : (
      <span className={styles.formation} data-none={true} aria-hidden='true' />
    )

  const picked = interaction.picked
  const isPicked = (card: string) =>
    picked !== undefined &&
    picked.post === index &&
    picked.owner === position &&
    picked.card === card

  const stackItems = side.cards.map((card, i) => {
    // Ids come from the tracker; fall back to position if it lags a render.
    const entry = entries[i]?.data === card ? entries[i] : undefined
    const id = entry?.id ?? `${tid}:${i}:${card}`
    const face = (
      <TableCard
        id={id}
        size='sm'
        front={<CardFace card={card} />}
        enterFrom={entry?.enterFrom}
        className={styles.card}
      />
    )
    const style = { '--i': i } as CSSProperties
    const target = sideTarget ? null : (interaction.cardTarget?.(index, position, card) ?? null)
    if (target) {
      return (
        <button
          key={id}
          type='button'
          className={hinted ? `${styles.item} ${hintTargetClass}` : styles.item}
          data-target={true}
          style={style}
          aria-label={target.label}
          onClick={target.onClick}
          {...testId(`${tid}-card-${i}`)}
        >
          {face}
          {hinted && <HintMarker />}
        </button>
      )
    }
    return (
      <span
        key={id}
        className={styles.item}
        style={style}
        data-picked={isPicked(card) || undefined}
        {...testId(`${tid}-card-${i}`)}
      >
        {face}
      </span>
    )
  })

  const stack = (
    <>
      {/* Footprint of this post's capacity: where the cards will lie. */}
      <span className={styles.well} aria-hidden='true' />
      {stackItems}
    </>
  )

  const sideLabel = `${name}: ${describeSide(post, side)}`
  const vars = { '--n': count, '--cap': post.capacity } as CSSProperties

  if (sideTarget) {
    return (
      <div className={styles.sideWrap} data-position={position}>
        <button
          type='button'
          className={hinted ? `${styles.side} ${hintTargetClass}` : styles.side}
          data-position={position}
          data-target={true}
          data-count={count}
          style={vars}
          aria-label={`${sideTarget.label}. ${sideLabel}`}
          onClick={sideTarget.onClick}
          {...testId(tid)}
        >
          {stack}
          {hinted && <HintMarker />}
        </button>
        {hint}
      </div>
    )
  }

  return (
    <div className={styles.sideWrap} data-position={position}>
      {/* biome-ignore lint/a11y/useSemanticElements: a fieldset would add form chrome to a board side */}
      <div
        className={styles.side}
        data-position={position}
        data-count={count}
        style={vars}
        role='group'
        aria-label={sideLabel}
        {...testId(tid)}
      >
        {stack}
      </div>
      {hint}
    </div>
  )
}

interface MarkerProps {
  post: Post
  index: number
  owner: 'self' | 'opp' | undefined
  /** "Post 3, secured by marshal." Shown as a tooltip, never inside the marker. */
  status: string
  view: PostView
  capture: PostCapture | undefined
  target: Affordance | null
  claim: Affordance | null
  /** Move hints on: outline and badge the marker when it is a target or claim. */
  hint: boolean
}

function Marker({ post, index, owner, status, view, capture, target, claim, hint }: MarkerProps) {
  const { t } = useTranslation()
  const tipId = useId()
  // Escape hides the tooltip until focus moves (WCAG 1.4.13 dismissible).
  const [tipDismissed, setTipDismissed] = useState(false)
  // Edge posts anchor the tooltip inward so the board never clips it.
  const edge = index < 2 ? 'start' : index > 6 ? 'end' : undefined
  // The drawing carries every state cue (shape, pattern and hue); the
  // label and tooltip carry the same state as text.
  const content = <Watchtower view={view} capture={capture} />

  // Claiming and terrain targeting never overlap (claims are offered only
  // with no card selected), so the marker itself is the one button.
  const action = claim ?? target
  const tip = [
    status,
    post.blizzard ? t('borderwatch.orders.blizzard') : '',
    post.trench ? t('borderwatch.orders.trench') : '',
  ]
    .filter(Boolean)
    .join(' · ')

  return (
    <div className={styles.markerWrap} data-edge={edge}>
      {action ? (
        <button
          type='button'
          className={hint ? `${styles.marker} ${hintTargetClass}` : styles.marker}
          data-owner={owner}
          data-target={target ? true : undefined}
          data-claim={claim ? true : undefined}
          aria-label={action.label}
          aria-describedby={tipId}
          onClick={action.onClick}
          onKeyDown={e => {
            if (e.key === 'Escape') setTipDismissed(true)
          }}
          onBlur={() => setTipDismissed(false)}
          {...testId(claim ? `bw-claim-${index}` : `bw-marker-${index}`)}
        >
          {content}
          {hint && <HintMarker />}
        </button>
      ) : (
        // Focusable without an action so keyboard users can open the same
        // owner tooltip that hover shows; the label carries its text.
        <div
          className={styles.marker}
          data-owner={owner}
          role='img'
          aria-label={tip}
          // biome-ignore lint/a11y/noNoninteractiveTabindex: focus exposes the tooltip
          tabIndex={0}
          onKeyDown={e => {
            if (e.key === 'Escape') setTipDismissed(true)
          }}
          onBlur={() => setTipDismissed(false)}
          {...testId(`bw-marker-${index}`)}
        >
          {content}
        </div>
      )}
      {/* The post group already carries this text for screen readers; the
          tooltip is the sighted equivalent, on hover or keyboard focus. */}
      <span
        className={styles.tip}
        data-dismissed={tipDismissed || undefined}
        id={tipId}
        role='tooltip'
        aria-hidden='true'
        {...testId(`bw-marker-tip-${index}`)}
      >
        {tip}
      </span>
    </div>
  )
}
