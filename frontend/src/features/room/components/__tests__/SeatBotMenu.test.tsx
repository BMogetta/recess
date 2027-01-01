import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { BotProfile } from '@/lib/schema-generated.zod'
import { SeatBotMenu } from '../SeatBotMenu'

function profile(name: string, rating?: number): BotProfile {
  return {
    name,
    iterations: 1,
    determinizations: 1,
    exploration_c: 1,
    aggressiveness: 0,
    risk_aversion: 0,
    ...(rating === undefined ? {} : { strength: { tictactoe: { rating, low: 0, high: 0 } } }),
  }
}

const PROFILES = [profile('easy', 100.4), profile('medium', 200), profile('hard')]

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

function setup(props: { adding?: boolean; locked?: boolean; onAddBot?: (p: string) => void } = {}) {
  const onAddBot = props.onAddBot ?? vi.fn()
  render(
    <SeatBotMenu
      index={1}
      profiles={PROFILES}
      gameId='tictactoe'
      adding={props.adding ?? false}
      locked={props.locked ?? props.adding ?? false}
      onAddBot={onAddBot}
    />,
  )
  return { onAddBot, trigger: screen.getByTestId('empty-seat-add-bot-1-trigger') }
}

describe('SeatBotMenu', () => {
  it('names the trigger after the seat and lists every profile in a menu', async () => {
    const { trigger } = setup()
    expect(trigger).toHaveAccessibleName('Add Bot')
    await userEvent.click(trigger)
    const items = screen.getAllByRole('menuitem')
    expect(items.map(i => i.textContent)).toEqual([
      'Easy (rating 100)',
      'Medium (rating 200)',
      'Hard',
    ])
  })

  it('adds the chosen profile and closes the menu', async () => {
    const { trigger, onAddBot } = setup()
    await userEvent.click(trigger)
    await userEvent.click(screen.getByTestId('empty-seat-1-bot-hard'))
    expect(onAddBot).toHaveBeenCalledExactlyOnceWith('hard')
    expect(screen.queryByRole('menu')).toBeNull()
  })

  it('works from the keyboard: open with Arrow Down, move, choose with Enter', async () => {
    const { trigger, onAddBot } = setup()
    trigger.focus()
    await userEvent.keyboard('{ArrowDown}')
    await nextFrame()
    expect(screen.getByTestId('empty-seat-1-bot-easy')).toHaveFocus()
    await userEvent.keyboard('{ArrowDown}{Enter}')
    expect(onAddBot).toHaveBeenCalledExactlyOnceWith('medium')
  })

  it('closes on Escape and returns focus to the seat', async () => {
    const { trigger } = setup()
    await userEvent.click(trigger)
    await nextFrame()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('menu')).toBeNull()
    expect(trigger).toHaveFocus()
  })

  it('does not add a bot while one is being added', async () => {
    const { trigger, onAddBot } = setup({ adding: true })
    expect(trigger).toHaveAccessibleName('Adding...')
    expect(trigger).toHaveAttribute('aria-busy', 'true')
    expect(trigger).toHaveAttribute('aria-disabled', 'true')
    await userEvent.click(trigger)
    expect(screen.queryByRole('menu')).toBeNull()
    expect(onAddBot).not.toHaveBeenCalled()
  })

  it('locks the other seats without marking them busy while an add is in flight', async () => {
    const { trigger, onAddBot } = setup({ adding: false, locked: true })
    expect(trigger).toHaveAccessibleName('Add Bot')
    expect(trigger).toHaveAttribute('aria-disabled', 'true')
    expect(trigger).not.toHaveAttribute('aria-busy')
    await userEvent.click(trigger)
    expect(screen.queryByRole('menu')).toBeNull()
    expect(onAddBot).not.toHaveBeenCalled()
  })
})
