import { HotkeyManager } from '@tanstack/react-hotkeys'
import { act, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ShortcutsButton } from '@/features/game/components/ShortcutsButton'
import { SurrenderModal } from '@/features/game/components/SurrenderModal'
import { GAME_RENDERERS, GAME_SHORTCUTS } from '@/games/registry'
import { DEFAULT_SETTINGS, type PlayerSettingMap } from '@/lib/api'
import en from '@/locales/en.json' with { type: 'json' }
import es from '@/locales/es.json' with { type: 'json' }
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { CARD_HAND_NAV_SHORTCUTS, HAND_HOTKEYS } from '@/ui/cards'
import {
  findBindingConflicts,
  GLOBAL_FIXED_SHORTCUTS,
  GLOBAL_HOTKEYS,
  NAMED_KEYS,
  scopesOverlap,
  useShortcutsHelp,
} from '@/ui/shortcuts'
import { BOARD_STAGE_SHORTCUTS, STAGE_HOTKEYS } from '@/ui/stage'
import { ToastProvider } from '@/ui/Toast'
import { ACTION_GROUPS, APP_HOTKEYS, GAME_SCOPE_USES } from '../catalog'
import { GlobalHotkeys } from '../GlobalHotkeys'
import { HotkeysRoot } from '../HotkeysRoot'
import { KeyboardBindings } from '../KeyboardBindings'

const update = vi.hoisted(() => vi.fn())
vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...actual,
    playerSettings: {
      get: vi.fn(),
      update: (...args: unknown[]) => {
        update(...args)
        return Promise.resolve({ player_id: 'p1', settings: {}, updated_at: '' })
      },
    },
  }
})
// The backend sync runs at once instead of after the debounce.
vi.mock('@tanstack/react-pacer', () => ({
  useDebouncedCallback: (fn: (...args: unknown[]) => unknown) => fn,
}))

function lookup(locale: unknown, key: string): unknown {
  return key.split('.').reduce<unknown>((node, part) => {
    if (node && typeof node === 'object') return (node as Record<string, unknown>)[part]
    return undefined
  }, locale)
}

/** The app root as `__root.tsx` mounts it: provider, global keys, overlay. */
function renderApp(ui: ReactNode = null, settings: Partial<PlayerSettingMap> = {}) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...settings }, hydratedFor: 'p1' })
  return render(
    <ToastProvider>
      <HotkeysRoot>
        <input aria-label='Chat message' />
        {ui}
        <GlobalHotkeys />
      </HotkeysRoot>
    </ToastProvider>,
  )
}

/** Settings' group, reduced to a titled section for the tests. */
function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section aria-label={title}>
      <h4>{title}</h4>
      {children}
    </section>
  )
}

beforeEach(() => {
  useAppStore.setState({
    player: { id: 'p1', username: 'alice', role: 'player', is_bot: false, created_at: '' },
    dmTarget: null,
    friendsOpen: false,
  })
  useShortcutsHelp.setState({ open: false, gameId: null })
  update.mockClear()
})

afterEach(() => {
  HotkeyManager.resetInstance()
})

describe('global actions', () => {
  it('opens and closes the overlay with ?', async () => {
    const user = userEvent.setup()
    renderApp()
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
    await user.keyboard('?')
    expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument()
    await user.keyboard('?')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
  })

  it('opens messages with C and friends with F', async () => {
    const user = userEvent.setup()
    renderApp()
    await user.keyboard('c')
    expect(useAppStore.getState().dmTarget).toBe('__inbox__')
    await user.keyboard('c')
    expect(useAppStore.getState().dmTarget).toBeNull()
    await user.keyboard('f')
    expect(useAppStore.getState().friendsOpen).toBe(true)
  })

  it('does nothing while typing in an input', async () => {
    const user = userEvent.setup()
    renderApp()
    const input = screen.getByRole('textbox', { name: 'Chat message' })
    await user.click(input)
    await user.keyboard('?cf')
    expect(input).toHaveValue('?cf')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
    expect(useAppStore.getState().dmTarget).toBeNull()
    expect(useAppStore.getState().friendsOpen).toBe(false)
  })

  it('does nothing while another dialog is open', async () => {
    const user = userEvent.setup()
    renderApp(<SurrenderModal onConfirm={vi.fn()} onCancel={vi.fn()} isPending={false} />)
    await user.keyboard('?c')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
    expect(useAppStore.getState().dmTarget).toBeNull()
  })

  it('needs a signed-in player for messages and friends', async () => {
    useAppStore.setState({ player: null })
    const user = userEvent.setup()
    renderApp()
    await user.keyboard('cf')
    expect(useAppStore.getState().dmTarget).toBeNull()
    expect(useAppStore.getState().friendsOpen).toBe(false)
  })

  it('uses the bindings saved in the player settings', async () => {
    const user = userEvent.setup()
    renderApp(null, { hotkeys: { 'global.chat': 'M', 'global.friends': null } })
    await user.keyboard('c')
    expect(useAppStore.getState().dmTarget).toBeNull()
    await user.keyboard('m')
    expect(useAppStore.getState().dmTarget).toBe('__inbox__')
    await user.keyboard('f')
    expect(useAppStore.getState().friendsOpen).toBe(false)
  })

  it('turns off single-key shortcuts when the player asks', async () => {
    const user = userEvent.setup()
    renderApp(null, { single_key_shortcuts: false, hotkeys: { 'global.friends': 'Mod+Shift+F' } })
    await user.keyboard('c')
    expect(useAppStore.getState().dmTarget).toBeNull()
    // Chords with a non-printing modifier keep working.
    await user.keyboard('{Control>}{Shift>}f{/Shift}{/Control}')
    await user.keyboard('{Meta>}{Shift>}f{/Shift}{/Meta}')
    expect(useAppStore.getState().friendsOpen).toBe(true)
  })
})

describe('ShortcutsButton', () => {
  it('opens the overlay with the current game', async () => {
    const user = userEvent.setup()
    renderApp(<ShortcutsButton gameId='borderwatch' />)
    const button = screen.getByRole('button', { name: 'Keyboard shortcuts' })
    expect(button).toHaveAttribute('aria-keyshortcuts', '?')
    expect(button).toHaveAttribute('title', 'Keyboard shortcuts (?)')
    await user.click(button)
    const game = screen.getByTestId('shortcuts-game')
    expect(within(game).getByRole('heading', { name: 'Borderwatch' })).toBeInTheDocument()
  })

  it('closes on Escape and gives focus back to the button', async () => {
    const user = userEvent.setup()
    renderApp(<ShortcutsButton gameId='borderwatch' />)
    const button = screen.getByRole('button', { name: 'Keyboard shortcuts' })
    await user.click(button)
    await user.keyboard('{Escape}')
    expect(screen.queryByTestId('shortcuts-overlay')).not.toBeInTheDocument()
    expect(button).toHaveFocus()
  })
})

describe('ShortcutsOverlay', () => {
  async function openFor(gameId: string | null, settings: Partial<PlayerSettingMap> = {}) {
    const user = userEvent.setup()
    renderApp(gameId ? <ShortcutsButton gameId={gameId} /> : null, settings)
    await user.keyboard('?')
  }

  it('lists the global, stage, hand and game actions from the catalog', async () => {
    await openFor('borderwatch')
    const general = screen.getByTestId('shortcuts-general')
    expect(within(general).getAllByRole('term')).toHaveLength(
      Object.keys(GAME_SHORTCUTS).length > 0
        ? Object.keys(GLOBAL_HOTKEYS).length + GLOBAL_FIXED_SHORTCUTS.length
        : 0,
    )
    expect(within(general).getByText('Open or close your messages')).toBeInTheDocument()
    const stage = screen.getByTestId('shortcuts-stage')
    expect(within(stage).getAllByRole('term')).toHaveLength(
      Object.keys(STAGE_HOTKEYS).length + BOARD_STAGE_SHORTCUTS.length,
    )
    // The nine hand keys share one row.
    const hand = screen.getByTestId('shortcuts-hand')
    expect(within(hand).getAllByRole('term')).toHaveLength(1)
    expect(within(screen.getByTestId('shortcut-hand.card1')).getAllByText(/^[1-9]$/)).toHaveLength(
      9,
    )
    const game = screen.getByTestId('shortcuts-game')
    expect(within(game).getByText(/Claim the lowest numbered post/)).toBeInTheDocument()
    expect(
      within(screen.getByTestId('shortcut-borderwatch.claim')).getByText('K'),
    ).toBeInTheDocument()
  })

  it('shows each player binding, and unbound actions as not set', async () => {
    await openFor('borderwatch', {
      hotkeys: { 'borderwatch.claim': 'J', 'borderwatch.pass': null },
    })
    expect(
      within(screen.getByTestId('shortcut-borderwatch.claim')).getByText('J'),
    ).toBeInTheDocument()
    expect(
      within(screen.getByTestId('shortcut-borderwatch.pass')).getByText('Not set'),
    ).toBeInTheDocument()
  })

  it('renders alternates and translated key names', async () => {
    await openFor('borderwatch')
    const confirm = screen.getByTestId('shortcut-borderwatch.confirm')
    const keys = within(confirm)
      .getAllByText((_, el) => el?.tagName === 'KBD')
      .map(k => k.textContent)
    expect(keys).toEqual(['Enter', 'Space'])
    expect(confirm).toHaveTextContent('or')
  })

  it('outside a game lists only the global actions', async () => {
    await openFor(null)
    expect(screen.getByTestId('shortcuts-general')).toBeInTheDocument()
    expect(screen.queryByTestId('shortcuts-stage')).not.toBeInTheDocument()
    expect(screen.queryByTestId('shortcuts-game')).not.toBeInTheDocument()
  })

  it('leaves out the hand section for a game without a hand', async () => {
    await openFor('tictactoe')
    expect(screen.getByTestId('shortcuts-stage')).toBeInTheDocument()
    expect(screen.queryByTestId('shortcuts-hand')).not.toBeInTheDocument()
    expect(screen.getByText(/Mark a square/)).toBeInTheDocument()
  })

  it('translates to Spanish', async () => {
    await i18n.changeLanguage('es')
    try {
      await openFor('rootaccess')
      expect(screen.getByRole('dialog', { name: 'Atajos de teclado' })).toBeInTheDocument()
      expect(screen.getAllByText('Flecha izquierda').length).toBeGreaterThan(0)
      expect(screen.getByText('Abrir o cerrar tus mensajes')).toBeInTheDocument()
    } finally {
      await i18n.changeLanguage('en')
    }
  })
})

describe('keyboard settings', () => {
  function renderBindings(settings: Partial<PlayerSettingMap> = {}) {
    return renderApp(<KeyboardBindings Group={Group} />, settings)
  }

  it('rebinds an action and saves it in the player settings', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-global.chat'))
    expect(screen.getByTestId('hotkey-row-global.chat')).toHaveTextContent('Press a key')
    await user.keyboard('m')
    expect(within(screen.getByTestId('hotkey-keys-global.chat')).getByText('M')).toBeInTheDocument()
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({ 'global.chat': 'M' })
    expect(update).toHaveBeenLastCalledWith(
      'p1',
      expect.objectContaining({ hotkeys: { 'global.chat': 'M' } }),
    )
  })

  it('refuses a key another action in the same scope uses, and keeps recording', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-global.chat'))
    await user.keyboard('f')
    expect(screen.getByTestId('hotkey-error-global.chat')).toHaveTextContent(
      'Already used by "Open or close the friends list" (General)',
    )
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({})
    await user.keyboard('m')
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({ 'global.chat': 'M' })
    expect(screen.queryByTestId('hotkey-error-global.chat')).not.toBeInTheDocument()
  })

  it('refuses a game key that a shared hand key of that game uses', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-borderwatch.claim'))
    await user.keyboard('1')
    expect(screen.getByTestId('hotkey-error-borderwatch.claim')).toHaveTextContent(
      'Pick card 1 of your hand',
    )
  })

  it('lets two games share a key', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-centralyard.guards'))
    await user.keyboard('k')
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({ 'centralyard.guards': 'K' })
  })

  it('cancels with Escape without closing anything else', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-global.chat'))
    await user.keyboard('{Escape}')
    expect(screen.getByTestId('hotkey-row-global.chat')).not.toHaveTextContent('Press a key')
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({})
  })

  it('unbinds with Backspace', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-global.chat'))
    await user.keyboard('{Backspace}')
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({ 'global.chat': null })
    expect(screen.getByTestId('hotkey-keys-global.chat')).toHaveTextContent('Not set')
  })

  it('resets one action, then all of them', async () => {
    const user = userEvent.setup()
    renderBindings({ hotkeys: { 'global.chat': 'M', 'borderwatch.claim': 'J' } })
    expect(within(screen.getByTestId('hotkey-keys-global.chat')).getByText('M')).toBeInTheDocument()
    await user.click(screen.getByTestId('hotkey-reset-global.chat'))
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({ 'borderwatch.claim': 'J' })
    expect(within(screen.getByTestId('hotkey-keys-global.chat')).getByText('C')).toBeInTheDocument()
    expect(screen.queryByTestId('hotkey-reset-global.chat')).not.toBeInTheDocument()
    await user.click(screen.getByTestId('hotkey-reset-all'))
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({})
    expect(screen.getByTestId('hotkey-reset-all')).toBeDisabled()
  })

  it('refuses a reset when the default key is taken by now', async () => {
    const user = userEvent.setup()
    renderBindings({ hotkeys: { 'global.chat': 'M', 'global.friends': 'C' } })
    await user.click(screen.getByTestId('hotkey-reset-global.chat'))
    expect(screen.getByTestId('hotkey-error-global.chat')).toHaveTextContent(
      'Open or close the friends list',
    )
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({
      'global.chat': 'M',
      'global.friends': 'C',
    })
  })

  it('keeps saved bindings of actions this build does not know', async () => {
    const user = userEvent.setup()
    renderBindings({ hotkeys: { 'futuregame.jump': 'J' } })
    await user.click(screen.getByTestId('hotkey-change-global.chat'))
    await user.keyboard('m')
    expect(useSettingsStore.getState().settings.hotkeys).toEqual({
      'futuregame.jump': 'J',
      'global.chat': 'M',
    })
  })

  it('lists every action of the catalog once, by group', () => {
    renderBindings()
    const listed = ACTION_GROUPS.flatMap(g => g.ids)
    expect(new Set(listed).size).toBe(listed.length)
    expect([...listed].sort()).toEqual(Object.keys(APP_HOTKEYS).sort())
    for (const id of listed) expect(screen.getByTestId(`hotkey-row-${id}`)).toBeInTheDocument()
  })

  it('a rebinding made in settings fires right away', async () => {
    const user = userEvent.setup()
    renderBindings()
    await user.click(screen.getByTestId('hotkey-change-global.friends'))
    await user.keyboard('y')
    act(() => (document.activeElement as HTMLElement | null)?.blur())
    await user.keyboard('y')
    expect(useAppStore.getState().friendsOpen).toBe(true)
  })
})

describe('catalog', () => {
  it('declares shortcuts for every game with a renderer', () => {
    for (const id of Object.keys(GAME_RENDERERS)) expect(GAME_SHORTCUTS[id], id).toBeDefined()
  })

  it('scopes each game action to its game', () => {
    for (const [id, game] of Object.entries(GAME_SHORTCUTS)) {
      for (const action of Object.values(game?.hotkeys ?? {})) {
        expect(action.scope, action.id).toBe(id)
        expect(action.id.startsWith(`${id}.`), action.id).toBe(true)
      }
    }
  })

  it('has no conflicting defaults on any platform', () => {
    for (const platform of ['mac', 'windows', 'linux'] as const) {
      for (const id of Object.keys(APP_HOTKEYS)) {
        const conflicts = findBindingConflicts(
          id,
          APP_HOTKEYS[id].hotkey,
          APP_HOTKEYS,
          GAME_SCOPE_USES,
          platform,
        )
        expect(
          conflicts.map(c => c.id),
          `${platform} ${id}`,
        ).toEqual([])
      }
    }
  })

  it('every action, group and key name exists in both locales', () => {
    const keys = [
      ...Object.values(APP_HOTKEYS).flatMap(a => [a.meta?.name, a.meta?.group]),
      ...ACTION_GROUPS.filter(g => !GAME_SHORTCUTS[g.scope]).map(g => g.title),
      ...[
        ...GLOBAL_FIXED_SHORTCUTS,
        ...BOARD_STAGE_SHORTCUTS,
        ...CARD_HAND_NAV_SHORTCUTS,
        ...Object.values(GAME_SHORTCUTS).flatMap(g => g?.fixed ?? []),
      ].map(s => s.action),
      ...Object.values(NAMED_KEYS),
    ].filter((k): k is string => Boolean(k))
    for (const key of keys) {
      expect(typeof lookup(en, key), `en ${key}`).toBe('string')
      expect(typeof lookup(es, key), `es ${key}`).toBe('string')
    }
  })

  // A game that starts using BoardStage or a hand must declare it, so the
  // overlay lists those keys and the conflict check knows they share a page.
  it('matches what each game renders', () => {
    const sources = import.meta.glob<string>(
      ['../../../games/*/**/*.tsx', '!../../../games/**/__tests__/**'],
      { query: '?raw', import: 'default', eager: true },
    )
    for (const [id, game] of Object.entries(GAME_SHORTCUTS)) {
      const code = Object.entries(sources)
        .filter(([path]) => path.includes(`/games/${id}/`))
        .map(([, text]) => text)
        .join('\n')
      expect(game?.boardStage, `${id} boardStage`).toBe(code.includes('<BoardStage'))
      expect(game?.hand, `${id} hand`).toBe(
        code.includes('<CardHand') || code.includes('useHandHotkeys('),
      )
      const listsHandNav = CARD_HAND_NAV_SHORTCUTS.every(s => game?.fixed.includes(s))
      expect(listsHandNav, `${id} hand navigation keys`).toBe(code.includes('<CardHand'))
    }
  })
})

describe('scopesOverlap', () => {
  const games = { a: { boardStage: true, hand: false }, b: { boardStage: false, hand: true } }

  it('global overlaps everything and a scope overlaps itself', () => {
    expect(scopesOverlap('global', 'a', games)).toBe(true)
    expect(scopesOverlap('hand', 'global', games)).toBe(true)
    expect(scopesOverlap('a', 'a', games)).toBe(true)
  })

  it('two games never overlap', () => {
    expect(scopesOverlap('a', 'b', games)).toBe(false)
  })

  it('a shared scope overlaps only the games that use it', () => {
    expect(scopesOverlap('stage', 'a', games)).toBe(true)
    expect(scopesOverlap('stage', 'b', games)).toBe(false)
    expect(scopesOverlap('b', 'hand', games)).toBe(true)
    expect(scopesOverlap('a', 'hand', games)).toBe(false)
  })

  it('hand and stage overlap when one game shows both', () => {
    expect(scopesOverlap('hand', 'stage', games)).toBe(false)
    expect(scopesOverlap('hand', 'stage', { ...games, c: { boardStage: true, hand: true } })).toBe(
      true,
    )
  })

  it('counts a press that fires another chord, like numpad 1 for 1', () => {
    const numpad = new KeyboardEvent('keydown', { key: '1', code: 'Numpad1' })
    const conflicts = findBindingConflicts(
      'borderwatch.claim',
      '[Numpad1]' as never,
      APP_HOTKEYS,
      GAME_SCOPE_USES,
      'windows',
      numpad,
    )
    expect(conflicts.map(c => c.id)).toContain('hand.card1')
  })

  it('finds the hand key a game action would collide with', () => {
    const conflicts = findBindingConflicts(
      'borderwatch.claim',
      '3',
      APP_HOTKEYS,
      GAME_SCOPE_USES,
      'windows',
    )
    expect(conflicts.map(c => c.id)).toEqual([HAND_HOTKEYS['hand.card3'].id])
  })
})
