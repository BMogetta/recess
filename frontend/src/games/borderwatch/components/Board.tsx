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
                ownerName={post.owner ? getUsername(post.owner) : ''}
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
      <p className={styles.legend}>{t('borderwatch.formationLegend')}</p>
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
  ownerName: string
  target: Affordance | null
  claim: Affordance | null
}

function Marker({ post, index, owner, ownerName, target, claim }: MarkerProps) {
  const { t } = useTranslation()
  const content = (
    <>
      <span className={styles.number} aria-hidden='true'>
        {index + 1}
      </span>
      <span className={styles.terrain} aria-hidden='true'>
        {post.blizzard && (
          <span className={styles.terrainTag} title={t('borderwatch.orders.blizzard')}>
            <svg
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth={2}
              aria-hidden='true'
            >
              <path d='M12 3v18M4.2 7.5l15.6 9M4.2 16.5l15.6-9' />
            </svg>
          </span>
        )}
        {post.trench && (
          <span className={styles.terrainTag} title={t('borderwatch.orders.trench')}>
            <svg
              viewBox='0 0 24 24'
              fill='none'
              stroke='currentColor'
              strokeWidth={2}
              aria-hidden='true'
            >
              <path d='M3 9h4v6h10V9h4' />
            </svg>
          </span>
        )}
      </span>
      {owner && (
        <span className={styles.secured} aria-hidden='true' {...testId(`bw-secured-${index}`)}>
          {ownerName}
        </span>
      )}
    </>
  )

  // Claiming and terrain targeting never overlap (claims are offered only
  // with no card selected), so the marker itself is the one button.
  const action = claim ?? target
  return (
    <div className={styles.markerWrap}>
      {action ? (
        <button
          type='button'
          className={styles.marker}
          data-owner={owner}
          data-target={target ? true : undefined}
          data-claim={claim ? true : undefined}
          aria-label={action.label}
          onClick={action.onClick}
          {...testId(claim ? `bw-claim-${index}` : `bw-marker-${index}`)}
        >
          {content}
          {claim && (
            <span className={styles.claimLabel} aria-hidden='true'>
              {t('borderwatch.action.claim')}
            </span>
          )}
        </button>
      ) : (
        <div className={styles.marker} data-owner={owner} {...testId(`bw-marker-${index}`)}>
          {content}
        </div>
      )}
    </div>
  )
}
