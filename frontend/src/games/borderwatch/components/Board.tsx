import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from './Board.module.css'
import { MiniCard, useCardName } from './CardFace'
import { isContested, sideOf } from './legality'
import type { BorderwatchState, Post, Side } from './types'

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
}

/** The nine Border Posts with both players' sides. @package */
export function Board({
  state,
  self,
  opponent,
  selfName,
  opponentName,
  selfIsViewer,
  getUsername,
  interaction,
}: Props) {
  const { t } = useTranslation()
  const describeSide = useSideDescription()

  function statusText(post: Post): string {
    if (isContested(post)) return t('borderwatch.post.contested')
    if (post.owner === self && selfIsViewer) return t('borderwatch.post.securedByYou')
    return t('borderwatch.post.securedBy', { name: getUsername(post.owner) })
  }

  return (
    <section className={styles.boardWrap} aria-label={t('borderwatch.board')}>
      <div className={styles.board} {...testId('bw-board')}>
        {state.posts.map((post, i) => {
          const terrain = [
            post.blizzard ? t('borderwatch.orders.blizzard') : null,
            post.trench ? t('borderwatch.orders.trench') : null,
          ].filter(Boolean)
          const claim = interaction.claim?.(i) ?? null
          const label = [
            t('borderwatch.post.label', { n: i + 1, status: statusText(post) }),
            terrain.length > 0 ? t('borderwatch.post.terrain', { list: terrain.join(', ') }) : '',
            claim ? t('borderwatch.post.claimable') : '',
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
                position='opp'
                name={opponentName}
                interaction={interaction}
              />
              <Marker
                post={post}
                index={i}
                owner={owner}
                status={t('borderwatch.post.label', { n: i + 1, status: statusText(post) })}
                target={interaction.markerTarget?.(i) ?? null}
                claim={claim}
              />
              <SideView
                post={post}
                index={i}
                side={sideOf(post, self)}
                position='self'
                name={selfName}
                interaction={interaction}
              />
            </div>
          )
        })}
      </div>
    </section>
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
  position: 'self' | 'opp'
  name: string
  interaction: BoardInteraction
}

function SideView({ post, index, side, position, name, interaction }: SideProps) {
  const { t } = useTranslation()
  const cardName = useCardName()
  const describeSide = useSideDescription()
  const sideTarget = position === 'self' ? (interaction.sideTarget?.(index) ?? null) : null
  const tid = `bw-side-${index}-${position === 'self' ? 'me' : 'opp'}`
  const slots = Array.from({ length: post.capacity }, (_, i) => side.cards[i] ?? null)

  const hint =
    side.cards.length > 0 ? (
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

  const slotNodes = slots.map((card, i) => {
    if (!card) {
      // biome-ignore lint/suspicious/noArrayIndexKey: slots are positional
      return <span key={i} className={styles.slot} data-empty={true} aria-hidden='true' />
    }
    const target = sideTarget ? null : (interaction.cardTarget?.(index, position, card) ?? null)
    if (target) {
      return (
        <button
          // biome-ignore lint/suspicious/noArrayIndexKey: slots are positional
          key={i}
          type='button'
          className={styles.slotButton}
          aria-label={target.label}
          onClick={target.onClick}
          {...testId(`${tid}-card-${i}`)}
        >
          <MiniCard card={card} />
        </button>
      )
    }
    return (
      <span
        // biome-ignore lint/suspicious/noArrayIndexKey: slots are positional
        key={i}
        className={styles.slot}
        title={cardName(card)}
        data-picked={isPicked(card) || undefined}
        {...testId(`${tid}-card-${i}`)}
      >
        <MiniCard card={card} />
      </span>
    )
  })

  const sideLabel = `${name}: ${describeSide(post, side)}`

  if (sideTarget) {
    return (
      <div className={styles.sideWrap} data-position={position}>
        <button
          type='button'
          className={styles.side}
          data-position={position}
          data-target={true}
          aria-label={`${sideTarget.label}. ${sideLabel}`}
          onClick={sideTarget.onClick}
          {...testId(tid)}
        >
          {slotNodes}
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
        role='group'
        aria-label={sideLabel}
        {...testId(tid)}
      >
        {slotNodes}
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
  target: Affordance | null
  claim: Affordance | null
}

const ICON_PROPS = {
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 2,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
} as const

/** Shield with a check: the post is secured. */
function SecuredIcon() {
  return (
    <svg {...ICON_PROPS} aria-hidden='true'>
      <path d='M12 3l7 3v5c0 4.5-3 8.2-7 10-4-1.8-7-5.5-7-10V6z' />
      <path d='M9 12l2 2 4-4' />
    </svg>
  )
}

/** Flag: the post can be claimed now. */
function ClaimIcon() {
  return (
    <svg {...ICON_PROPS} aria-hidden='true'>
      <path d='M5 21V4' />
      <path d='M5 4h11l-2 4 2 4H5' />
    </svg>
  )
}

function Marker({ post, index, owner, status, target, claim }: MarkerProps) {
  const { t } = useTranslation()
  const tipId = useId()
  // Escape hides the tooltip until focus moves (WCAG 1.4.13 dismissible).
  const [tipDismissed, setTipDismissed] = useState(false)
  // Edge posts anchor the tooltip inward so the board never clips it.
  const edge = index < 2 ? 'start' : index > 6 ? 'end' : undefined
  const content = (
    <>
      <span className={styles.number} aria-hidden='true'>
        {index + 1}
      </span>
      <span className={styles.icons} aria-hidden='true'>
        {claim ? (
          <span className={styles.icon} data-kind='claim'>
            <ClaimIcon />
          </span>
        ) : (
          owner && (
            <span className={styles.icon} data-kind='secured' {...testId(`bw-secured-${index}`)}>
              <SecuredIcon />
            </span>
          )
        )}
        {post.blizzard && (
          <span className={styles.icon} data-kind='terrain'>
            <svg {...ICON_PROPS} aria-hidden='true'>
              <path d='M12 3v18M4.2 7.5l15.6 9M4.2 16.5l15.6-9' />
            </svg>
          </span>
        )}
        {post.trench && (
          <span className={styles.icon} data-kind='terrain'>
            <svg {...ICON_PROPS} aria-hidden='true'>
              <path d='M3 9h4v6h10V9h4' />
            </svg>
          </span>
        )}
      </span>
    </>
  )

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
          className={styles.marker}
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
