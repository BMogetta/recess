import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type CardEntry, CardZone } from '@/ui/cards'
import { Icon } from '@/ui/icons'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import type { CardName } from './CardDisplay'
import { CardFace } from './CardFace'
import styles from './CentralDiscard.module.css'
import { DECK_ANCHOR } from './useCardIds'

interface Props {
  /** Discard pile in play order, with stable ids (see useRootAccessCardIds). */
  entries: CardEntry<CardName>[]
  /** Per-player piles, for the history modal. */
  discardPiles: Record<string, CardName[]>
  /** Resolve a player ID to a display username. */
  getUsername: (id: string) => string
  /** Anchor / drop target name of the pile. */
  anchorName: string
  /** Accept cards dragged from the hand. */
  acceptDrop?: boolean
}

const renderFace = (card: CardName) => <CardFace card={card} />

/** @package */
export function CentralDiscard({
  entries,
  discardPiles,
  getUsername,
  anchorName,
  acceptDrop = false,
}: Props) {
  const { t } = useTranslation()
  const [showHistory, setShowHistory] = useState(false)
  const total = entries.length
  const isEmpty = total === 0

  return (
    <div className={styles.wrapper} data-empty={isEmpty} {...testId('central-discard')}>
      {/* The button overlays the pile instead of wrapping it, so the cards'
          printed text is not part of its name and the zone is not nested in
          a control. */}
      <div className={styles.pile}>
        {/* Decorative here: the button opens the full history. */}
        <div aria-hidden='true'>
          <CardZone
            cards={entries}
            renderCard={renderFace}
            layout='pile'
            label={t('rootaccess.discards')}
            anchorName={anchorName}
            acceptDrop={acceptDrop}
            exitTo={DECK_ANCHOR}
            maxVisible={4}
            showCount={true}
            emptyLabel={t('rootaccess.discards')}
          />
        </div>
        <button
          type='button'
          disabled={isEmpty}
          className={styles.pileButton}
          onClick={() => !isEmpty && setShowHistory(true)}
          aria-label={isEmpty ? t('rootaccess.discardEmpty') : t('rootaccess.openDiscardHistory')}
        />
      </div>

      {showHistory && total > 0 && (
        <ModalOverlay onClose={() => setShowHistory(false)}>
          <div
            className={styles.historyModal}
            role='dialog'
            aria-modal='true'
            aria-labelledby='discard-history-title'
            {...testId('central-discard-history')}
          >
            <header className={styles.historyHeader}>
              <h2 id='discard-history-title' className={styles.historyTitle}>
                {t('rootaccess.discardHistory')}
              </h2>
              <button
                type='button'
                className='btn btn-ghost btn-sm'
                onClick={() => setShowHistory(false)}
                aria-label={t('common.closeDialog')}
              >
                <Icon name='close' />
              </button>
            </header>
            <section
              className={styles.historyBody}
              aria-labelledby='discard-history-title'
              // biome-ignore lint/a11y/noNoninteractiveTabindex: scrollable with nothing focusable inside, so keyboard users focus it to scroll
              tabIndex={0}
            >
              {Object.entries(discardPiles)
                .filter(([, cards]) => cards.length > 0)
                .map(([playerId, cards]) => (
                  <div key={playerId} className={styles.playerGroup}>
                    <span className={styles.playerName}>{getUsername(playerId)}</span>
                    <div className={styles.cardRow}>
                      {cards.map((card, i) => (
                        <div
                          // biome-ignore lint/suspicious/noArrayIndexKey: a player's discards are append-only, so position is identity
                          key={`${card}-${i}`}
                          className={styles.historyCard}
                        >
                          <CardFace card={card as CardName} />
                        </div>
                      ))}
                    </div>
                  </div>
                ))}
            </section>
          </div>
        </ModalOverlay>
      )}
    </div>
  )
}
