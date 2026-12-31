import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { BotSection } from '../BotSection'

const profiles = [
  {
    name: 'easy',
    iterations: 100,
    determinizations: 5,
    exploration_c: 1.4,
    aggressiveness: 0.3,
    risk_aversion: 0.5,
  },
  {
    name: 'medium',
    iterations: 500,
    determinizations: 10,
    exploration_c: 1.4,
    aggressiveness: 0.5,
    risk_aversion: 0.5,
  },
  {
    name: 'hard',
    iterations: 2000,
    determinizations: 20,
    exploration_c: 1.4,
    aggressiveness: 0.7,
    risk_aversion: 0.3,
  },
]

const base = {
  profiles,
  selectedProfile: 'medium',
  onSelectProfile: vi.fn(),
  onAdd: vi.fn(),
  adding: false,
  error: null,
}

describe('BotSection', () => {
  it('renders profile options', () => {
    render(<BotSection {...base} />)
    const select = screen.getByTestId('add-bot-select')
    expect(select).toBeInTheDocument()
    expect(select.querySelectorAll('option')).toHaveLength(3)
  })

  it('capitalizes profile names', () => {
    render(<BotSection {...base} />)
    const options = screen.getByTestId('add-bot-select').querySelectorAll('option')
    expect(options[0]).toHaveTextContent('Easy')
    expect(options[1]).toHaveTextContent('Medium')
    expect(options[2]).toHaveTextContent('Hard')
  })

  it('calls onAdd when clicking add', () => {
    const onAdd = vi.fn()
    render(<BotSection {...base} onAdd={onAdd} />)
    fireEvent.click(screen.getByTestId('add-bot-btn'))
    expect(onAdd).toHaveBeenCalledTimes(1)
  })

  it('shows Adding... when adding', () => {
    render(<BotSection {...base} adding={true} />)
    expect(screen.getByTestId('add-bot-btn')).toHaveTextContent('Adding...')
    expect(screen.getByTestId('add-bot-btn')).toBeDisabled()
  })

  it('calls onSelectProfile when changing selection', () => {
    const onSelectProfile = vi.fn()
    render(<BotSection {...base} onSelectProfile={onSelectProfile} />)
    fireEvent.change(screen.getByTestId('add-bot-select'), { target: { value: 'hard' } })
    expect(onSelectProfile).toHaveBeenCalledWith('hard')
  })
})

describe('BotSection difficulty help', () => {
  it('describes the selected profile and previews the bot name', () => {
    render(<BotSection {...base} selectedProfile='hard' nextBotNumber={2} />)
    const hint = screen.getByTestId('add-bot-hint')
    expect(hint).toHaveTextContent('Searches deeply and punishes mistakes.')
    expect(hint).toHaveTextContent('Joins as Bot Hard #2')
    expect(screen.getByLabelText('Difficulty')).toHaveAttribute('aria-describedby', hint.id)
  })
})

describe('BotSection measured strength', () => {
  const measured = profiles.map(p =>
    p.name === 'easy'
      ? p
      : { ...p, strength: { tictactoe: { rating: 1216.6, low: 1075, high: 1383 } } },
  )

  it('shows the rating next to each measured profile for the room game', () => {
    render(<BotSection {...base} profiles={measured} gameId='tictactoe' />)
    const options = screen.getByTestId('add-bot-select').querySelectorAll('option')
    expect(options[0]).toHaveTextContent(/^Easy$/)
    expect(options[1]).toHaveTextContent('Medium (rating 1217)')
  })

  it('describes the selected profile rating and its interval in text', () => {
    render(<BotSection {...base} profiles={measured} gameId='tictactoe' />)
    expect(screen.getByTestId('add-bot-strength')).toHaveTextContent(
      'Measured rating 1217 in this game (95% range 1075 to 1383). A bot playing random moves rates 0.',
    )
  })

  it('shows no rating for a game the benchmark did not measure', () => {
    render(<BotSection {...base} profiles={measured} gameId='borderwatch' />)
    expect(screen.queryByTestId('add-bot-strength')).not.toBeInTheDocument()
    const options = screen.getByTestId('add-bot-select').querySelectorAll('option')
    expect(options[1]).toHaveTextContent(/^Medium$/)
  })
})
