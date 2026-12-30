import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { CARD_GALLERY_SIZES, Card, CardGallery, type CardGalleryEntry } from '@/ui/cards'
import { CardBack } from './CardBack'
import { ModuleCard } from './ModuleCard'
import type { CableColor, HandCard } from './types'
import { VALUES } from './types'

const SYSTEMS: CableColor[] = ['RED', 'BLUE', 'GREEN', 'YELLOW', 'WHITE', 'MULTI']

/** Hidden cards in each clue state the face can show. */
const HIDDEN: { key: string; caption: string; knowledge: HandCard['knowledge'] }[] = [
  {
    key: 'hidden-none',
    caption: 'Hidden, no clues',
    knowledge: {
      colors: [...SYSTEMS],
      values: [...VALUES],
      color_clues: [],
      value_clue: 0,
      touched: false,
    },
  },
  {
    key: 'hidden-color',
    caption: 'Hidden, colour clue',
    knowledge: {
      colors: ['RED'],
      values: [2, 3, 4, 5],
      color_clues: ['RED'],
      value_clue: 0,
      touched: true,
    },
  },
  {
    key: 'hidden-full',
    // Advanced Mode worst case: every colour clue touched a multicolor card
    // (multicolor itself is never named), plus a value clue.
    caption: 'Hidden, all clues',
    knowledge: {
      colors: ['MULTI'],
      values: [4],
      color_clues: ['RED', 'BLUE', 'GREEN', 'YELLOW', 'WHITE'],
      value_clue: 4,
      touched: true,
    },
  },
]

/** Discard groups draw small cards down to 16px wide (0.62 of a 36px tall slot). */
const SIZES = [{ width: 16, title: 'Discard group card, 16px' }, ...CARD_GALLERY_SIZES]

/** ModuleCard sizes itself by height: --cp-card-size for a card `width` wide. */
function slotStyle(width: number): CSSProperties {
  return { '--cp-card-size': `${width / 0.71}px` } as CSSProperties
}

/**
 * Every Containment Protocol card (each system and value), hidden cards in
 * each clue state and the deck back, at every size the game uses. Rendered
 * by the dev preview and checked by the card text spec.
 *
 * @package
 */
export function ContainmentProtocolCardGallery() {
  const { t } = useTranslation()
  const entries: CardGalleryEntry[] = [
    ...SYSTEMS.flatMap(color =>
      VALUES.map(value => ({
        key: `${color}_${value}`,
        caption: `${color} ${value}`,
        render: (width: number) => (
          <span style={slotStyle(width)}>
            <ModuleCard color={color} value={value} label={`${color} ${value}`} />
          </span>
        ),
      })),
    ),
    ...HIDDEN.map(h => ({
      key: h.key,
      caption: h.caption,
      render: (width: number) => (
        <span style={slotStyle(width)}>
          <ModuleCard
            color=''
            value={0}
            knowledge={h.knowledge}
            showKnowledge={false}
            label={h.caption}
          />
        </span>
      ),
    })),
    {
      key: 'back',
      caption: 'Back',
      render: () => <Card front={<CardBack />} hoverLift={false} />,
    },
  ]
  return (
    <CardGallery
      id='containmentprotocol'
      title={t('lobby.gameNames.containmentprotocol')}
      entries={entries}
      sizes={SIZES}
    />
  )
}
