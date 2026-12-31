import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import { describe, expect, it, vi } from 'vitest'
import { GAME_RENDERERS, GAME_SHORTCUTS } from '@/games/registry'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }
import { CARD_HAND_NAV_SHORTCUTS } from '@/ui/cards'
import { NAMED_KEYS } from '@/ui/shortcuts'
import { BOARD_STAGE_SHORTCUTS } from '@/ui/stage'
import { ShortcutsButton } from '../ShortcutsButton'
import { GENERAL_SHORTCUTS, ShortcutsOverlay } from '../ShortcutsOverlay'
import { SurrenderModal } from '../SurrenderModal'

function lookup(locale: unknown, key: string): unknown {
  return key.split('.').reduce<unknown>((node, part) => {
    if (node && typeof node === 'object') return (node as Record<string, unknown>)[part]
    return undefined
  }, locale)
}

function renderButton(gameId = 'borderwatch') {
  return render(
    <>
      <input aria-label='Chat message' />
      <ShortcutsButton gameId={gameId} />
    </>,
  )
}

describe('ShortcutsButton', () => {
  it('opens the overlay on ?', async () => {
    const user = userEvent.setup()
    renderButton()
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
    await user.keyboard('?')
    expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument()
  })

  it('opens the overlay from the help button', async () => {
    const user = userEvent.setup()
    renderButton()
    const button = screen.getByRole('button', { name: 'Keyboard shortcuts' })
    expect(button).toHaveAttribute('aria-keyshortcuts', '?')
    await user.click(button)
    expect(screen.getByTestId('shortcuts-overlay')).toBeInTheDocument()
  })

  it('does not open while typing in an input', async () => {
    const user = userEvent.setup()
    renderButton()
    const input = screen.getByRole('textbox', { name: 'Chat message' })
    await user.click(input)
    await user.keyboard('?')
    expect(input).toHaveValue('?')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
  })

  it('does not open over another dialog', async () => {
    const user = userEvent.setup()
    render(
      <>
        <ShortcutsButton gameId='borderwatch' />
        <SurrenderModal onConfirm={vi.fn()} onCancel={vi.fn()} isPending={false} />
      </>,
    )
    await user.keyboard('?')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
  })

  it('closes on Escape and gives focus back to the button', async () => {
    const user = userEvent.setup()
    renderButton()
    const button = screen.getByRole('button', { name: 'Keyboard shortcuts' })
    await user.click(button)
    expect(screen.getByTestId('shortcuts-overlay')).toBeInTheDocument()
    await user.keyboard('{Escape}')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
    expect(button).toHaveFocus()
  })
})

describe('ShortcutsOverlay', () => {
  it('lists the general, stage and game shortcuts from data', () => {
    render(
      <ShortcutsOverlay gameId='borderwatch' game={GAME_SHORTCUTS.borderwatch} onClose={vi.fn()} />,
    )
    const stage = screen.getByTestId('shortcuts-stage')
    expect(within(stage).getAllByRole('term')).toHaveLength(BOARD_STAGE_SHORTCUTS.length)
    expect(within(stage).getByText('Show the whole board')).toBeInTheDocument()
    const game = screen.getByTestId('shortcuts-game')
    expect(within(game).getByRole('heading', { name: 'Borderwatch' })).toBeInTheDocument()
    expect(within(game).getAllByRole('term')).toHaveLength(
      GAME_SHORTCUTS.borderwatch!.shortcuts.length,
    )
    expect(within(game).getByText(/Cancel the play you started/)).toBeInTheDocument()
    expect(within(screen.getByTestId('shortcuts-general')).getAllByRole('term')).toHaveLength(
      GENERAL_SHORTCUTS.length,
    )
  })

  it('renders chords and alternatives with translated key names', () => {
    render(
      <ShortcutsOverlay gameId='borderwatch' game={GAME_SHORTCUTS.borderwatch} onClose={vi.fn()} />,
    )
    const wheel = screen.getByTestId('shortcut-shortcuts.stage.wheel')
    const keys = within(wheel)
      .getAllByText((_, el) => el?.tagName === 'KBD')
      .map(k => k.textContent)
    expect(keys).toEqual(['Ctrl', 'Wheel', 'Cmd', 'Wheel'])
    expect(wheel).toHaveTextContent('or')
  })

  it('leaves out the board section for a game without a stage', () => {
    render(
      <ShortcutsOverlay gameId='tictactoe' game={GAME_SHORTCUTS.tictactoe} onClose={vi.fn()} />,
    )
    expect(screen.queryByTestId('shortcuts-stage')).not.toBeInTheDocument()
    expect(screen.getByText(/This game has no keys of its own/)).toBeInTheDocument()
  })

  it('translates to Spanish', async () => {
    await i18n.changeLanguage('es')
    try {
      render(
        <ShortcutsOverlay gameId='rootaccess' game={GAME_SHORTCUTS.rootaccess} onClose={vi.fn()} />,
      )
      expect(screen.getByRole('dialog', { name: 'Atajos de teclado' })).toBeInTheDocument()
      expect(screen.getByText('Flecha izquierda')).toBeInTheDocument()
    } finally {
      await i18n.changeLanguage('en')
    }
  })
})

describe('shortcut data', () => {
  it('declares a list for every game with a renderer', () => {
    for (const id of Object.keys(GAME_RENDERERS)) expect(GAME_SHORTCUTS[id], id).toBeDefined()
  })

  it('every action and key name exists in both locales', () => {
    const all = [
      ...GENERAL_SHORTCUTS,
      ...BOARD_STAGE_SHORTCUTS,
      ...CARD_HAND_NAV_SHORTCUTS,
      ...Object.values(GAME_SHORTCUTS).flatMap(g => g?.shortcuts ?? []),
    ]
    const keys = [...all.map(s => s.action), ...Object.values(NAMED_KEYS)]
    for (const key of keys) {
      expect(typeof lookup(en, key), `en ${key}`).toBe('string')
      expect(typeof lookup(es, key), `es ${key}`).toBe('string')
    }
  })

  // A game that starts using BoardStage or CardHand must list their keys.
  it('matches what each game renders', () => {
    const sources = import.meta.glob<string>(
      ['../../../../games/*/**/*.tsx', '!../../../../games/**/__tests__/**'],
      { query: '?raw', import: 'default', eager: true },
    )
    for (const [id, game] of Object.entries(GAME_SHORTCUTS)) {
      const code = Object.entries(sources)
        .filter(([path]) => path.includes(`/games/${id}/`))
        .map(([, text]) => text)
        .join('\n')
      expect(game?.boardStage, `${id} boardStage`).toBe(code.includes('<BoardStage'))
      const listsHand = CARD_HAND_NAV_SHORTCUTS.every(s => game?.shortcuts.includes(s))
      expect(listsHand, `${id} hand keys`).toBe(code.includes('<CardHand'))
    }
  })
})
