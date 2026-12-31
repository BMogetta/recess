import { useTranslation } from 'react-i18next'
import { type CardEntry, CardHand, HandSortMenu, type HandSortMode, useHandOrder } from '@/ui/cards'
import { HintText, TooltipWrapper, useHintsEnabled } from '@/ui/hints'
import { CARD_EFFECT_KEYS, CARD_META, type CardName } from './CardDisplay'
import { CardFace } from './CardFace'
import styles from './HandDisplay.module.css'
import { DECK_ANCHOR, LOCAL_HAND_ANCHOR } from './useCardIds'

interface Props {
  cards: CardName[]
  /** Stable ids per card (same order as `cards`). Defaults to name + position. */
  ids?: string[]
  selectedCard: CardName | null
  /** Which copy is selected when the hand holds duplicates. */
  selectedId?: string | null
  disabled: boolean
  onSelect: (card: CardName, id: string) => void
  /** Activating the selected card again, or dropping it on the discard pile. */
  onPlay?: (card: CardName, id: string) => unknown
  onDeselect?: () => void
  blockedCards?: CardName[]
  /** Anchor name of the zone cards can be dragged onto. */
  dropTarget?: string
}

const RA_SORT_MODES: readonly HandSortMode[] = ['drawn', 'value', 'manual']
const RA_SORT_KEYS = { value: (c: CardName) => [CARD_META[c].value] }

const renderFace = (card: CardName) => (
  <div className={styles.face}>
    <CardFace card={card} />
  </div>
)

/** @package */
export function HandDisplay({
  cards,
  ids,
  selectedCard,
  selectedId,
  disabled,
  onSelect,
  onPlay,
  onDeselect,
  blockedCards = [],
  dropTarget,
}: Props) {
  const { t } = useTranslation()
  const hintsEnabled = useHintsEnabled()

  const entries: CardEntry<CardName>[] = cards.map((card, i) => ({
    id: ids?.[i] ?? `${card}-${i}`,
    data: card,
    // No label: the face already prints the value, name and effect, and the
    // button is named by that text.
    disabled: blockedCards.includes(card),
  }))

  const handOrder = useHandOrder('rootaccess', entries, RA_SORT_KEYS, RA_SORT_MODES)

  // Without an explicit id, fall back to the first copy of the selected name.
  const effectiveSelectedId =
    selectedId ?? (selectedCard ? (entries.find(e => e.data === selectedCard)?.id ?? null) : null)

  if (cards.length === 0) {
    return (
      <div className={styles.empty}>
        <span>{t('rootaccess.noCards')}</span>
      </div>
    )
  }

  return (
    <CardHand
      cards={handOrder.cards}
      renderCard={renderFace}
      label={t('rootaccess.yourHand')}
      selectedId={effectiveSelectedId}
      inactive={disabled}
      onSelect={entry => {
        if (entry) onSelect(entry.data, entry.id)
        else onDeselect?.()
      }}
      onPlay={onPlay ? entry => onPlay(entry.data, entry.id) : undefined}
      dragToPlay={Boolean(onPlay && dropTarget)}
      anchorName={LOCAL_HAND_ANCHOR}
      enterFrom={DECK_ANCHOR}
      onReorder={handOrder.reorder}
      movedLabel={(position, count) => t('game.handSort.moved', { position, count })}
      reorderHint={t('game.handSort.reorderNote')}
      toolbar={
        <HandSortMenu mode={handOrder.mode} modes={handOrder.modes} onChange={handOrder.setMode} />
      }
      decorate={
        hintsEnabled
          ? (entry, card) => (
              <TooltipWrapper
                text={`${CARD_META[entry.data].label}: ${t(CARD_EFFECT_KEYS[entry.data])}`}
              >
                {card}
              </TooltipWrapper>
            )
          : undefined
      }
      renderCaption={entry =>
        entry.disabled ? (
          hintsEnabled ? (
            <HintText text={t('rootaccess.mustPlay')} />
          ) : (
            <span className={styles.blockedLabel}>{t('rootaccess.mustPlay')}</span>
          )
        ) : null
      }
    />
  )
}
