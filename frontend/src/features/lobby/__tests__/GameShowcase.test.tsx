import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { GameInfo } from '@/lib/schema-generated.zod'
import { GameShowcase } from '../components/GameShowcase'

const GAMES: GameInfo[] = [
  { id: 'rootaccess', name: 'Root Access', min_players: 2, max_players: 4, settings: [] },
  { id: 'borderwatch', name: 'Borderwatch', min_players: 2, max_players: 2, settings: [] },
  {
    id: 'containmentprotocol',
    name: 'Containment Protocol',
    min_players: 2,
    max_players: 5,
    settings: [],
    cooperative: true,
  },
  { id: 'tictactoe', name: 'TicTacToe', min_players: 2, max_players: 2, settings: [] },
  { id: 'newgame', name: 'Newgame', min_players: 3, max_players: 3, settings: [] },
]

function Harness({ initial = 'rootaccess' }: { initial?: string }) {
  const [selected, setSelected] = useState(initial)
  return (
    <GameShowcase games={GAMES} selectedId={selected} onSelect={setSelected}>
      <button type='button'>action</button>
    </GameShowcase>
  )
}

const stageName = () => screen.getByTestId('showcase-name').textContent

describe('GameShowcase', () => {
  it('features the selected game with its facts and the actions', () => {
    render(<Harness />)
    expect(stageName()).toBe('Root Access')
    const stage = screen.getByTestId('showcase-stage')
    expect(stage).toHaveTextContent('2–4 players')
    expect(stage).toHaveTextContent('15–20 min')
    expect(screen.getByRole('button', { name: 'action' })).toBeInTheDocument()
    expect(screen.getByTestId('game-option-rootaccess')).toHaveAttribute('aria-selected', 'true')
  })

  it('selects a game from its tile', () => {
    render(<Harness />)
    fireEvent.click(screen.getByTestId('game-option-borderwatch'))
    expect(stageName()).toBe('Borderwatch')
    expect(screen.getByTestId('showcase-stage')).toHaveTextContent('Orders')
  })

  it('moves between tiles with the arrow keys, Home and End, wrapping around', () => {
    render(<Harness />)
    const first = screen.getByTestId('game-option-rootaccess')
    first.focus()
    fireEvent.keyDown(first, { key: 'ArrowLeft' })
    expect(stageName()).toBe('Newgame')
    expect(screen.getByTestId('game-option-newgame')).toHaveFocus()
    fireEvent.keyDown(document.activeElement as Element, { key: 'Home' })
    expect(stageName()).toBe('Root Access')
    fireEvent.keyDown(document.activeElement as Element, { key: 'ArrowRight' })
    expect(stageName()).toBe('Borderwatch')
    fireEvent.keyDown(document.activeElement as Element, { key: 'End' })
    expect(stageName()).toBe('Newgame')
  })

  it('keeps only the selected tile in the tab order', () => {
    render(<Harness initial='tictactoe' />)
    const tabs = screen.getAllByRole('tab')
    expect(tabs.filter(t => t.tabIndex === 0).map(t => t.id)).toEqual([
      screen.getByTestId('game-option-tictactoe').id,
    ])
  })

  it('steps with the previous and next buttons and announces the position', () => {
    render(<Harness />)
    fireEvent.click(screen.getByTestId('showcase-next'))
    expect(stageName()).toBe('Borderwatch')
    expect(screen.getByText('2 of 5: Borderwatch')).toBeInTheDocument()
    fireEvent.click(screen.getByTestId('showcase-prev'))
    fireEvent.click(screen.getByTestId('showcase-prev'))
    expect(stageName()).toBe('Newgame')
    // A tab announces itself, so picking one clears the live text.
    fireEvent.click(screen.getByTestId('game-option-tictactoe'))
    expect(screen.queryByText(/of 5:/)).toBeNull()
  })

  it('badges the ranked game and cooperative games only', () => {
    render(<Harness initial='tictactoe' />)
    expect(screen.getByTestId('showcase-badge-ranked')).toBeInTheDocument()
    fireEvent.click(screen.getByTestId('game-option-containmentprotocol'))
    expect(screen.queryByTestId('showcase-badge-ranked')).toBeNull()
    expect(screen.getByTestId('showcase-badge-coop')).toBeInTheDocument()
  })

  it('shows a game without a vignette, pitch or duration by its name alone', () => {
    render(<Harness initial='newgame' />)
    expect(stageName()).toBe('Newgame')
    expect(screen.getByTestId('showcase-stage')).not.toHaveTextContent('min')
  })

  it('renders only the actions when no game is playable', () => {
    render(
      <GameShowcase games={[]} selectedId='' onSelect={() => {}}>
        <button type='button'>action</button>
      </GameShowcase>,
    )
    expect(screen.getByRole('button', { name: 'action' })).toBeInTheDocument()
    expect(screen.queryByRole('tablist')).toBeNull()
  })
})

describe('GameShowcase solo games', () => {
  const games: GameInfo[] = [
    { ...GAMES[0], solo: true },
    { id: 'borderwatch', name: 'Borderwatch', min_players: 2, max_players: 2, settings: [] },
  ]

  function renderSelected(selectedId: string) {
    render(
      <GameShowcase games={games} selectedId={selectedId} onSelect={() => {}}>
        <button type='button'>action</button>
      </GameShowcase>,
    )
  }

  it('badges a game with solo play and counts from one player', () => {
    renderSelected('rootaccess')
    expect(screen.getByTestId('showcase-badge-solo')).toHaveTextContent('Solo')
    expect(screen.getByTestId('showcase-stage')).toHaveTextContent('1–4 players')
    expect(screen.getByTestId('game-option-rootaccess')).toHaveTextContent('1–4 players')
  })

  it('keeps the table count and no solo badge for other games', () => {
    renderSelected('borderwatch')
    expect(screen.queryByTestId('showcase-badge-solo')).toBeNull()
    expect(screen.getByTestId('showcase-stage')).toHaveTextContent('2 players')
  })
})
