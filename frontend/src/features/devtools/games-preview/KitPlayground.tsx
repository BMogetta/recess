import { useRef, useState } from 'react'
import {
  type CardEntry,
  CardHand,
  CardPile,
  CardTable,
  CardZone,
  OpponentHand,
  type ReducedMotionSetting,
} from '@/ui/cards'
import { testId } from '@/utils/testId'
import styles from './KitPlayground.module.css'

// A neutral 52-card face so the kit can be exercised without any game.
interface PlayingCard {
  rank: string
  suit: 'spades' | 'hearts' | 'diamonds' | 'clubs'
}

const SUIT_GLYPH: Record<PlayingCard['suit'], string> = {
  spades: '♠',
  hearts: '♥',
  diamonds: '♦',
  clubs: '♣',
}

const RANKS = ['A', '2', '3', '4', '5', '6', '7', '8', '9', '10', 'J', 'Q', 'K']
const SUITS: PlayingCard['suit'][] = ['spades', 'hearts', 'diamonds', 'clubs']

function buildDeck(): CardEntry<PlayingCard>[] {
  const deck: CardEntry<PlayingCard>[] = []
  // Interleave suits so consecutive draws look varied.
  for (const rank of RANKS) {
    for (const suit of SUITS) {
      deck.push({ id: `${rank}${suit[0]}`, data: { rank, suit }, label: `${rank} of ${suit}` })
    }
  }
  // Fixed permutation (17 is coprime with 52) so every load deals the same.
  return deck.map((_, i) => deck[(i * 17) % deck.length])
}

function Face({ card }: { card: PlayingCard }) {
  const red = card.suit === 'hearts' || card.suit === 'diamonds'
  return (
    <div className={styles.face} data-red={red}>
      <span className={styles.corner}>
        {card.rank}
        <span>{SUIT_GLYPH[card.suit]}</span>
      </span>
      <span className={styles.pip}>{SUIT_GLYPH[card.suit]}</span>
      <span className={`${styles.corner} ${styles.cornerFlip}`}>
        {card.rank}
        <span>{SUIT_GLYPH[card.suit]}</span>
      </span>
    </div>
  )
}

const renderFace = (card: PlayingCard) => <Face card={card} />

interface TableState {
  deck: CardEntry<PlayingCard>[]
  hand: CardEntry<PlayingCard>[]
  board: CardEntry<PlayingCard>[]
  discard: CardEntry<PlayingCard>[]
  opponent: number
}

function initialTable(): TableState {
  const deck = buildDeck()
  return {
    hand: deck.slice(0, 5),
    board: deck.slice(5, 7),
    discard: deck.slice(7, 9),
    deck: deck.slice(9),
    opponent: 4,
  }
}

/**
 * Game-agnostic playground for the card kit: every movement the kit
 * supports, driven by plain state changes on card ids.
 */
export function KitPlayground() {
  const [table, setTable] = useState(initialTable)
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [reduced, setReduced] = useState<ReducedMotionSetting>('user')
  const [handSize, setHandSize] = useState(5)
  const flipped = useRef(false)

  function move(id: string, to: 'board' | 'discard' | 'hand') {
    setTable(t => {
      const all = [...t.hand, ...t.board, ...t.discard]
      const card = all.find(c => c.id === id)
      if (!card) return t
      const without = {
        hand: t.hand.filter(c => c.id !== id),
        board: t.board.filter(c => c.id !== id),
        discard: t.discard.filter(c => c.id !== id),
      }
      return { ...t, ...without, [to]: [...without[to], { ...card, faceDown: false }] }
    })
    setSelectedId(null)
  }

  function draw() {
    setTable(t => {
      if (t.deck.length === 0) return t
      const [top, ...rest] = t.deck
      return { ...t, deck: rest, hand: [...t.hand, top] }
    })
  }

  function opponentPlays() {
    setTable(t => {
      if (t.opponent === 0 || t.deck.length === 0) return t
      const [top, ...rest] = t.deck
      return {
        ...t,
        deck: rest,
        opponent: t.opponent - 1,
        board: [...t.board, { ...top, enterFrom: 'kit:opponent' }],
      }
    })
  }

  function flipBoard() {
    flipped.current = !flipped.current
    setTable(t => ({ ...t, board: t.board.map(c => ({ ...c, faceDown: flipped.current })) }))
  }

  function dealHand() {
    setTable(t => {
      const n = Math.max(0, handSize - t.hand.length)
      return { ...t, hand: [...t.hand, ...t.deck.slice(0, n)], deck: t.deck.slice(n) }
    })
  }

  return (
    <CardTable reducedMotion={reduced}>
      <div className={styles.root} {...testId('kit-playground')}>
        <div className={styles.controls}>
          <button type='button' className='btn btn-secondary btn-sm' onClick={draw}>
            Draw
          </button>
          <button
            type='button'
            className='btn btn-secondary btn-sm'
            disabled={!selectedId}
            onClick={() => selectedId && move(selectedId, 'board')}
          >
            Play to board
          </button>
          <button
            type='button'
            className='btn btn-secondary btn-sm'
            disabled={!selectedId}
            onClick={() => selectedId && move(selectedId, 'discard')}
          >
            Discard
          </button>
          <button type='button' className='btn btn-secondary btn-sm' onClick={flipBoard}>
            Flip board
          </button>
          <button type='button' className='btn btn-secondary btn-sm' onClick={opponentPlays}>
            Opponent plays
          </button>
          <button
            type='button'
            className='btn btn-secondary btn-sm'
            onClick={() => setTable(t => ({ ...t, opponent: Math.min(7, t.opponent + 1) }))}
          >
            Opponent draws
          </button>
          <label className={styles.inline}>
            Hand of
            <input
              className='input'
              type='number'
              min={1}
              max={12}
              value={handSize}
              onChange={e => setHandSize(Number(e.target.value))}
              aria-label='Hand size to deal'
            />
          </label>
          <button type='button' className='btn btn-secondary btn-sm' onClick={dealHand}>
            Deal
          </button>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            aria-pressed={reduced === 'always'}
            onClick={() => setReduced(r => (r === 'always' ? 'user' : 'always'))}
            {...testId('kit-reduced-motion')}
          >
            Reduced motion: {reduced === 'always' ? 'on' : 'system'}
          </button>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={() => {
              setTable(initialTable())
              setSelectedId(null)
            }}
          >
            Reset
          </button>
        </div>

        <div className={styles.opponent}>
          <span className={styles.caption}>Opponent</span>
          <OpponentHand
            count={table.opponent}
            anchorName='kit:opponent'
            enterFrom='kit:deck'
            label='Opponent hand'
          />
        </div>

        <div className={styles.table}>
          <div className={styles.slot}>
            <CardPile
              count={table.deck.length}
              anchorName='kit:deck'
              onDraw={draw}
              label={`Deck, ${table.deck.length} cards`}
            />
            <span className={styles.caption}>Deck</span>
          </div>
          <div className={`${styles.slot} ${styles.boardSlot}`}>
            <CardZone
              cards={table.board}
              renderCard={renderFace}
              layout='row'
              label='Board'
              anchorName='kit:board'
              acceptDrop={true}
              onCardClick={entry => move(entry.id, 'hand')}
              emptyLabel='Board'
            />
            <span className={styles.caption}>Board (click a card to take it back)</span>
          </div>
          <div className={styles.slot}>
            <CardZone
              cards={table.discard}
              renderCard={renderFace}
              layout='pile'
              label='Discard pile'
              anchorName='kit:discard'
              acceptDrop={true}
              showCount={true}
              emptyLabel='Discard'
            />
            <span className={styles.caption}>Discard</span>
          </div>
        </div>

        <CardHand
          cards={table.hand}
          renderCard={renderFace}
          label='Your hand'
          selectedId={selectedId}
          onSelect={entry => setSelectedId(entry?.id ?? null)}
          onPlay={(entry, target) => move(entry.id, target === 'kit:discard' ? 'discard' : 'board')}
          dragToPlay={true}
          anchorName='kit:hand'
          enterFrom='kit:deck'
          emptyLabel='Hand is empty'
        />
        <p className={styles.help}>
          Click a card to select it, click again (or Enter) to play it to the board. Drag onto the
          board or the discard. Arrow keys move between cards, Escape clears the selection.
        </p>
      </div>
    </CardTable>
  )
}
