import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { GameSettingsButton } from '../GameSettingsButton'

vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...actual,
    playerSettings: {
      get: vi.fn(),
      update: () => Promise.resolve({ player_id: 'p1', settings: {}, updated_at: '' }),
    },
  }
})

afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

describe('GameSettingsButton', () => {
  it('renders nothing for a game without settings', () => {
    render(<GameSettingsButton gameId='tictactoe' />)
    expect(screen.queryByRole('button', { name: 'Open game settings' })).not.toBeInTheDocument()
  })

  it('opens the game settings at the table and changes one from the keyboard', async () => {
    const user = userEvent.setup()
    render(<GameSettingsButton gameId='rootaccess' />)
    const open = screen.getByRole('button', { name: 'Open game settings' })
    expect(open).toHaveAttribute('aria-expanded', 'false')

    await user.click(open)
    expect(open).toHaveAttribute('aria-expanded', 'true')
    const panel = screen.getByRole('dialog', { name: 'Game settings' })
    const toggle = within(panel).getByRole('switch', { name: 'Play without confirmation' })
    expect(toggle).toHaveAttribute('aria-checked', 'false')

    toggle.focus()
    await user.keyboard('{Enter}')
    expect(toggle).toHaveAttribute('aria-checked', 'true')
    expect(useSettingsStore.getState().settings.game_settings).toEqual({
      rootaccess: { play_without_confirmation: true },
    })

    await user.keyboard('{Escape}')
    expect(screen.queryByRole('dialog', { name: 'Game settings' })).not.toBeInTheDocument()
  })
})
