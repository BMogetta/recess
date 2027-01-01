import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { TFunction } from 'i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HotkeysRoot } from '@/features/shortcuts/HotkeysRoot'
import { DEFAULT_SETTINGS, type PlayerSettingMap } from '@/lib/api'
import { i18n } from '@/lib/i18n'
import { applyPreferences } from '@/lib/preferences'
import { applySkin, SKINS } from '@/lib/skins'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { defaultAvatarSpec } from '@/ui/avatar'
import { categorySummaries, Settings, SettingsDialog } from '../Settings'
import { ToastProvider } from '../Toast'

// ---------------------------------------------------------------------------
// Mocks
// ---------------------------------------------------------------------------

// Mock @tanstack/react-pacer so useDebouncedCallback executes synchronously
// in tests — we don't want to deal with timers for the debounce itself.
// Feature flags: off unless a test turns one on.
const flagState = vi.hoisted(() => ({ on: new Set<string>() }))
vi.mock('@unleash/proxy-client-react', () => ({
  useFlag: (name: string) => flagState.on.has(name),
  useFlagsStatus: () => ({ flagsReady: true }),
}))

vi.mock('@tanstack/react-pacer', () => ({
  useDebouncedCallback: (fn: (...args: unknown[]) => unknown) => fn,
}))

// Mock the playerSettings API — we test optimistic update independently from
// the network call.
vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...actual,
    // A non-1.0 music default so the unmute test can tell the channel's own
    // default apart from a generic full-volume fallback.
    DEFAULT_SETTINGS: { ...actual.DEFAULT_SETTINGS, volume_music: 0.6 },
    playerSettings: {
      get: vi.fn(),
      update: vi.fn().mockResolvedValue({ player_id: 'p1', settings: {}, updated_at: '' }),
    },
  }
})

// The block list comes from user-service; each test sets what it returns.
const mockListBlocks = vi.fn().mockResolvedValue([])
const mockUnblock = vi.fn().mockResolvedValue(undefined)
vi.mock('@/features/friends/api', () => ({
  blocks: {
    list: (...args: unknown[]) => mockListBlocks(...args),
    block: vi.fn(),
    unblock: (...args: unknown[]) => mockUnblock(...args),
  },
}))

vi.mock('@/lib/skins', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/skins')>()
  return {
    ...actual,
    applySkin: vi.fn(),
  }
})

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

function renderSettings(onClose = vi.fn(), overrides: Partial<PlayerSettingMap> = {}) {
  // Ensure the store has a player so Settings can read player.id.
  useAppStore.setState({
    player: {
      id: 'player-1',
      username: 'alice',
      role: 'player',
      is_bot: false,
      created_at: '',
    },
  })
  useSettingsStore.setState({
    settings: { ...DEFAULT_SETTINGS, ...overrides },
  })

  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })

  return render(
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <Settings onClose={onClose} />
      </ToastProvider>
    </QueryClientProvider>,
  )
}

const CATEGORY_NAMES = [
  'Appearance',
  'Accessibility',
  'Gameplay',
  'Games',
  'Keyboard',
  'Sound',
  'Notifications',
  'Privacy and safety',
]

function categoryNav() {
  return screen.getByRole('navigation', { name: 'Settings categories' })
}

/** Click a category in the sidebar (desktop) or the list (phone). */
function openCategory(name: string) {
  fireEvent.click(within(categoryNav()).getByRole('button', { name }))
}

/** Make the phone query match, as on a viewport of 640px or less. */
function mockPhone() {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: query === '(max-width: 640px)',
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
}

const originalMatchMedia = window.matchMedia

/** Render Settings and open one category, as a player would. */
function renderAt(category: string) {
  renderSettings()
  openCategory(category)
}

beforeEach(() => {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS }, hydratedFor: 'player-1' })
  localStorage.clear()
})

afterEach(() => {
  flagState.on.clear()
  window.matchMedia = originalMatchMedia
  vi.clearAllMocks()
})

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

describe('Settings rendering', () => {
  it('renders the settings title', () => {
    renderSettings()
    expect(screen.getByRole('heading', { level: 2, name: 'Settings' })).toBeInTheDocument()
  })

  it('lists the categories in order', () => {
    renderSettings()
    const names = within(categoryNav())
      .getAllByRole('button')
      .map(b => b.textContent)
    expect(names).toEqual(CATEGORY_NAMES)
  })

  it('calls onClose when close button is clicked', () => {
    const onClose = vi.fn()
    renderSettings(onClose)
    fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onClose).toHaveBeenCalledOnce()
  })
})

// ---------------------------------------------------------------------------
// Categories (desktop sidebar)
// ---------------------------------------------------------------------------

describe('category sidebar', () => {
  it('opens on Appearance, marked as the current category', () => {
    renderSettings()
    const appearance = within(categoryNav()).getByRole('button', { name: 'Appearance' })
    expect(appearance).toHaveAttribute('aria-current', 'true')
    expect(screen.getByRole('region', { name: 'Appearance' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Obsidian' })).toBeInTheDocument()
    expect(screen.queryByRole('switch', { name: 'Show Move Hints' })).toBeNull()
  })

  it('switches the panel to the clicked category', () => {
    renderSettings()
    openCategory('Gameplay')
    expect(screen.getByRole('region', { name: 'Gameplay' })).toBeInTheDocument()
    expect(screen.getByRole('switch', { name: 'Show Move Hints' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Obsidian' })).toBeNull()
    const nav = within(categoryNav())
    expect(nav.getByRole('button', { name: 'Gameplay' })).toHaveAttribute('aria-current', 'true')
    expect(nav.getByRole('button', { name: 'Appearance' })).not.toHaveAttribute('aria-current')
    // The desktop list has no summaries and no Back button.
    expect(screen.queryByTestId('settings-summary-gameplay')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Back' })).toBeNull()
  })

  it.each([
    ['Appearance', ['Theme', 'Layout and language', 'Chat']],
    ['Accessibility', ['Text', 'Contrast and color', 'Motion']],
    ['Gameplay', ['During a match']],
    ['Games', ['Root Access']],
    ['Sound', ['Output', 'Channels', 'Interface', 'Music']],
    ['Notifications', ['Notify me about', 'Alerts', 'Quiet hours']],
    ['Privacy and safety', ['Visibility', 'Who can reach you', 'Blocked Players']],
  ])('groups %s under its labels', (category, groups) => {
    renderSettings()
    openCategory(category)
    const panel = screen.getByRole('region', { name: category })
    const labels = within(panel)
      .getAllByRole('heading', { level: 4 })
      .map(h => h.textContent)
    expect(labels).toEqual(groups)
  })

  it('moves focus between categories with the arrow keys, Home and End', () => {
    renderSettings()
    const nav = within(categoryNav())
    const appearance = nav.getByRole('button', { name: 'Appearance' })
    appearance.focus()
    fireEvent.keyDown(appearance, { key: 'ArrowDown' })
    expect(nav.getByRole('button', { name: 'Accessibility' })).toHaveFocus()
    fireEvent.keyDown(document.activeElement!, { key: 'End' })
    expect(nav.getByRole('button', { name: 'Privacy and safety' })).toHaveFocus()
    fireEvent.keyDown(document.activeElement!, { key: 'ArrowDown' })
    expect(appearance).toHaveFocus()
    fireEvent.keyDown(appearance, { key: 'ArrowUp' })
    expect(nav.getByRole('button', { name: 'Privacy and safety' })).toHaveFocus()
    fireEvent.keyDown(document.activeElement!, { key: 'Home' })
    expect(appearance).toHaveFocus()
    // Moving focus does not switch the category; Enter or a click does.
    expect(appearance).toHaveAttribute('aria-current', 'true')
  })
})

// ---------------------------------------------------------------------------
// Phone: category list that drills in
// ---------------------------------------------------------------------------

describe('phone layout', () => {
  beforeEach(mockPhone)

  it('starts on the category list with a live summary for each', () => {
    renderSettings()
    expect(screen.queryByRole('region')).toBeNull()
    const nav = within(categoryNav())
    expect(nav.getByRole('button', { name: 'Appearance' })).toHaveAccessibleDescription(
      'Obsidian, Comfortable, English',
    )
    expect(screen.getByTestId('settings-summary-sound')).toHaveTextContent('Master 100%')
  })

  it('drills into a category, then Back returns and restores focus', () => {
    renderSettings()
    openCategory('Sound')
    expect(screen.queryByRole('navigation')).toBeNull()
    expect(screen.getByRole('region', { name: 'Sound' })).toBeInTheDocument()
    const back = screen.getByRole('button', { name: 'Back' })
    expect(back).toHaveFocus()

    fireEvent.click(back)
    expect(screen.queryByRole('region')).toBeNull()
    expect(within(categoryNav()).getByRole('button', { name: 'Sound' })).toHaveFocus()
  })

  it('updates a summary after a change inside the category', () => {
    renderSettings()
    openCategory('Sound')
    fireEvent.click(screen.getByRole('switch', { name: 'Mute All' }))
    fireEvent.click(screen.getByRole('button', { name: 'Back' }))
    expect(screen.getByTestId('settings-summary-sound')).toHaveTextContent('Muted')
  })
})

// ---------------------------------------------------------------------------
// Summaries
// ---------------------------------------------------------------------------

describe('categorySummaries', () => {
  const t = i18n.t.bind(i18n) as unknown as TFunction

  it('describes the default settings', () => {
    expect(categorySummaries({ ...DEFAULT_SETTINGS }, 0, t)).toEqual({
      appearance: 'Obsidian, Comfortable, English',
      accessibility: 'Text: Medium',
      gameplay: 'Hints on, confirm off, timer on',
      games: 'Settings for 1 game',
      keyboard: 'Changed keys: 0, single keys on',
      sound: 'Master 100%',
      notifications: '3 of 3 on, sound on',
      privacy: 'DMs: anyone, blocked: 0',
    })
  })

  it('reflects non-default choices', () => {
    const s = {
      ...DEFAULT_SETTINGS,
      theme: 'parchment' as const,
      density: 'compact' as const,
      language: 'es' as const,
      font_size: 'large' as const,
      high_contrast: true,
      color_vision: 'tritanopia' as const,
      animation_speed: 'none' as const,
      confirm_move: true,
      mute_all: true,
      dnd_enabled: true,
      dnd_start: '23:00',
      dnd_end: '07:30',
      allow_dms: 'friends_only' as const,
      hotkeys: { 'global.chat': 'M', 'borderwatch.pass': null },
      single_key_shortcuts: false,
    }
    expect(categorySummaries(s, 2, t)).toEqual({
      appearance: 'Parchment, Compact, Español',
      accessibility: 'Text: Large, high contrast, tritanopia, reduced motion',
      gameplay: 'Hints on, confirm on, timer on',
      games: 'Settings for 1 game',
      keyboard: 'Changed keys: 2, single keys off',
      sound: 'Muted',
      notifications: 'Quiet 23:00 to 07:30',
      privacy: 'DMs: friends only, blocked: 2',
    })
  })

  it('counts the notification toggles that are on', () => {
    const s = { ...DEFAULT_SETTINGS, notify_dm: false, notify_sound: false }
    expect(categorySummaries(s, 0, t).notifications).toBe('2 of 3 on, sound off')
  })
})

// ---------------------------------------------------------------------------
// Skin controls
// ---------------------------------------------------------------------------

describe('keyboard category', () => {
  function renderKeyboard(onClose = vi.fn()) {
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS }, hydratedFor: 'player-1' })
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={queryClient}>
        <ToastProvider>
          <HotkeysRoot>
            <SettingsDialog onClose={onClose} />
          </HotkeysRoot>
        </ToastProvider>
      </QueryClientProvider>,
    )
    openCategory('Keyboard')
    return onClose
  }

  it('turns single-key shortcuts off', () => {
    renderKeyboard()
    const toggle = screen.getByTestId('settings-single-key-shortcuts')
    expect(toggle).toHaveAttribute('aria-checked', 'true')
    fireEvent.click(toggle)
    expect(useSettingsStore.getState().settings.single_key_shortcuts).toBe(false)
  })

  it('lists the rebindable actions', () => {
    renderKeyboard()
    expect(screen.getByTestId('hotkey-row-global.chat')).toHaveTextContent(
      'Open or close your messages',
    )
    expect(screen.getByTestId('hotkey-row-borderwatch.claim')).toBeInTheDocument()
  })

  it('Escape while recording cancels the recording, not the dialog', async () => {
    const onClose = renderKeyboard()
    fireEvent.click(screen.getByTestId('hotkey-change-global.chat'))
    expect(screen.getByTestId('hotkey-row-global.chat')).toHaveTextContent('Press a key')
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape', code: 'Escape' })
    await waitFor(() =>
      expect(screen.getByTestId('hotkey-row-global.chat')).not.toHaveTextContent('Press a key'),
    )
    expect(onClose).not.toHaveBeenCalled()
    expect(screen.getByTestId('settings-dialog')).toBeInTheDocument()
  })
})

describe('Skin picker', () => {
  it('renders a button for each skin', () => {
    renderSettings()
    SKINS.forEach(skin => {
      expect(screen.getByRole('button', { name: skin.name })).toBeInTheDocument()
    })
  })

  it('marks the current skin as active', () => {
    // DEFAULT_SETTINGS.theme is 'obsidian'
    renderSettings()
    const obsidianBtn = screen.getByRole('button', { name: 'Obsidian' })
    expect(obsidianBtn.className).toMatch(/skinOptionActive/)
  })

  it('updates store when a skin is clicked', () => {
    renderSettings()
    fireEvent.click(screen.getByRole('button', { name: 'Parchment' }))
    expect(useSettingsStore.getState().settings.theme).toBe('parchment')
  })

  it('calls applySkin with the selected skin id', () => {
    renderSettings()
    fireEvent.click(screen.getByRole('button', { name: 'Slate' }))
    expect(applySkin).toHaveBeenCalledWith('slate')
  })

  it('only one skin is active at a time', () => {
    renderSettings()
    fireEvent.click(screen.getByRole('button', { name: 'Ivory' }))
    const activeButtons = SKINS.map(s => screen.getByRole('button', { name: s.name })).filter(btn =>
      btn.className.includes('skinOptionActive'),
    )
    expect(activeButtons).toHaveLength(1)
  })
})

// ---------------------------------------------------------------------------
// Toggle controls
// ---------------------------------------------------------------------------
describe('ToggleRow', () => {
  it('renders with default checked state', () => {
    renderAt('Gameplay')
    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    expect(toggle).toHaveAttribute('aria-checked', 'true')
  })

  it('optimistically updates store on click', () => {
    renderAt('Gameplay')
    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    fireEvent.click(toggle)
    expect(useSettingsStore.getState().settings.show_move_hints).toBe(false)
  })

  it('reflects updated state after click', () => {
    renderAt('Gameplay')
    const toggle = screen.getByRole('switch', { name: 'Confirm Move' })
    // Default is false — click should enable it.
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-checked', 'true')
  })

  it('mute all toggle updates store', () => {
    renderAt('Sound')
    const toggle = screen.getByRole('switch', { name: 'Mute All' })
    expect(toggle).not.toBeDisabled()
    expect(toggle).toHaveAttribute('aria-checked', String(DEFAULT_SETTINGS.mute_all))
    fireEvent.click(toggle)
    expect(useSettingsStore.getState().settings.mute_all).toBe(!DEFAULT_SETTINGS.mute_all)
  })
})

// ---------------------------------------------------------------------------
// Select controls
// ---------------------------------------------------------------------------

describe('SelectRow', () => {
  it('renders with default value', () => {
    renderAt('Accessibility')
    const select = screen.getByDisplayValue('Medium')
    expect(select).toBeInTheDocument()
  })

  it('optimistically updates store on change', () => {
    renderAt('Privacy and safety')
    const select = screen.getByRole('combobox', { name: 'Allow DMs' })
    fireEvent.change(select, { target: { value: 'nobody' } })
    expect(useSettingsStore.getState().settings.allow_dms).toBe('nobody')
  })
})

// ---------------------------------------------------------------------------
// Volume controls
// ---------------------------------------------------------------------------

describe('VolumeRow', () => {
  it('renders volume slider', () => {
    renderAt('Sound')
    const slider = screen.getByRole('slider', { name: 'Master Volume volume' })
    expect(slider).toBeInTheDocument()
  })

  it('volume slider is interactive', () => {
    renderAt('Sound')
    const slider = screen.getByRole('slider', { name: 'Master Volume volume' })
    expect(slider).not.toBeDisabled()
    fireEvent.change(slider, { target: { value: '0.5' } })
    expect(useSettingsStore.getState().settings.volume_master).toBe(0.5)
  })

  it('unmuting restores the level the channel had before muting', () => {
    renderAt('Sound')
    fireEvent.change(screen.getByRole('slider', { name: 'SFX volume' }), {
      target: { value: '0.35' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Mute SFX' }))
    expect(useSettingsStore.getState().settings.volume_sfx).toBe(0)
    fireEvent.click(screen.getByRole('button', { name: 'Unmute SFX' }))
    expect(useSettingsStore.getState().settings.volume_sfx).toBe(0.35)
  })

  it('unmuting a channel saved as muted restores that channel default', () => {
    renderSettings(vi.fn(), { volume_music: 0 })
    openCategory('Sound')
    fireEvent.click(screen.getByRole('button', { name: 'Unmute Music' }))
    expect(useSettingsStore.getState().settings.volume_music).toBe(0.6)
  })
})

// ---------------------------------------------------------------------------
// localStorage cache
// ---------------------------------------------------------------------------

describe('localStorage cache', () => {
  it('writes to localStorage on setting change', () => {
    renderAt('Gameplay')
    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    fireEvent.click(toggle)

    const cached = localStorage.getItem('tf:settings:player-1')
    expect(cached).not.toBeNull()
    const parsed = JSON.parse(cached!)
    expect(parsed.show_move_hints).toBe(false)
  })
})

// ---------------------------------------------------------------------------
// Backend sync
// ---------------------------------------------------------------------------

describe('backend sync', () => {
  it('calls playerSettings.update on setting change', async () => {
    const { playerSettings } = await import('@/lib/api')
    renderAt('Gameplay')

    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    await act(async () => {
      fireEvent.click(toggle)
    })

    expect(playerSettings.update).toHaveBeenCalledOnce()
  })
})

describe('Games category', () => {
  const SWITCH = 'Play without confirmation'

  it('lists a switch per game setting, off by default', () => {
    renderAt('Games')
    expect(screen.getByRole('switch', { name: SWITCH })).toHaveAttribute('aria-checked', 'false')
  })

  it('saves the switch under game_settings for that game, locally and to the server', async () => {
    const { playerSettings } = await import('@/lib/api')
    renderAt('Games')
    await act(async () => {
      fireEvent.click(screen.getByRole('switch', { name: SWITCH }))
    })
    expect(screen.getByRole('switch', { name: SWITCH })).toHaveAttribute('aria-checked', 'true')
    expect(useSettingsStore.getState().settings.game_settings).toEqual({
      rootaccess: { play_without_confirmation: true },
    })
    expect(JSON.parse(localStorage.getItem('tf:settings:player-1') ?? '{}').game_settings).toEqual({
      rootaccess: { play_without_confirmation: true },
    })
    expect(playerSettings.update).toHaveBeenLastCalledWith(
      'player-1',
      expect.objectContaining({
        game_settings: { rootaccess: { play_without_confirmation: true } },
      }),
    )
  })

  it('shows a stored value and switches it off again', async () => {
    renderSettings(vi.fn(), { game_settings: { rootaccess: { play_without_confirmation: true } } })
    openCategory('Games')
    expect(screen.getByRole('switch', { name: SWITCH })).toHaveAttribute('aria-checked', 'true')
    await act(async () => {
      fireEvent.click(screen.getByRole('switch', { name: SWITCH }))
    })
    expect(useSettingsStore.getState().settings.game_settings).toEqual({
      rootaccess: { play_without_confirmation: false },
    })
  })
})

// ---------------------------------------------------------------------------
// Appearance, notification and privacy preferences
// ---------------------------------------------------------------------------

describe('preferences', () => {
  afterEach(() => {
    // Resets every <html> attribute and Motion's skipAnimations.
    applyPreferences(DEFAULT_SETTINGS)
  })

  it('persists the emoji skin tone chosen under Appearance', async () => {
    const { playerSettings } = await import('@/lib/api')
    renderSettings()
    const select = screen.getByRole('combobox', { name: 'Emoji Skin Tone' })
    expect(select).toHaveValue('default')
    await act(async () => {
      fireEvent.change(select, { target: { value: 'medium-dark' } })
    })
    expect(useSettingsStore.getState().settings.emoji_skin_tone).toBe('medium-dark')
    expect(JSON.parse(localStorage.getItem('tf:settings:player-1') ?? '{}').emoji_skin_tone).toBe(
      'medium-dark',
    )
    expect(playerSettings.update).toHaveBeenLastCalledWith(
      'player-1',
      expect.objectContaining({ emoji_skin_tone: 'medium-dark' }),
    )
  })

  it('persists the interface sound profile chosen under Sound', async () => {
    const { playerSettings } = await import('@/lib/api')
    renderAt('Sound')
    const select = screen.getByRole('combobox', { name: 'Interface sounds' })
    expect(select).toHaveValue('classic')
    expect(
      within(select)
        .getAllByRole('option')
        .map(o => o.getAttribute('value')),
    ).toEqual(['classic', 'tabletop', 'minimal', 'retro', 'off'])
    await act(async () => {
      fireEvent.change(select, { target: { value: 'tabletop' } })
    })
    expect(useSettingsStore.getState().settings.ui_sound_profile).toBe('tabletop')
    expect(JSON.parse(localStorage.getItem('tf:settings:player-1') ?? '{}').ui_sound_profile).toBe(
      'tabletop',
    )
    expect(playerSettings.update).toHaveBeenLastCalledWith(
      'player-1',
      expect.objectContaining({ ui_sound_profile: 'tabletop' }),
    )
  })

  it('offers the lobby music profiles and no music, and persists the choice', async () => {
    const { playerSettings } = await import('@/lib/api')
    renderAt('Sound')
    const select = screen.getByRole('combobox', { name: 'Lobby music' })
    expect(select).toHaveValue('tavern')
    expect(
      within(select)
        .getAllByRole('option')
        .map(o => [o.getAttribute('value'), o.textContent]),
    ).toEqual([
      ['tavern', 'Tavern'],
      ['lounge', 'Lounge'],
      ['retro', 'Retro'],
      ['nature', 'Nature'],
      ['off', 'No music'],
    ])
    await act(async () => {
      fireEvent.change(select, { target: { value: 'off' } })
    })
    expect(useSettingsStore.getState().settings.lobby_music).toBe('off')
    expect(playerSettings.update).toHaveBeenLastCalledWith(
      'player-1',
      expect.objectContaining({ lobby_music: 'off' }),
    )
  })

  it('offers every accent of the current theme and applies the chosen one', () => {
    renderSettings()
    for (const name of ['Theme default', 'Rose', 'Teal', 'Azure', 'Violet']) {
      expect(screen.getByRole('button', { name })).toBeInTheDocument()
    }
    expect(screen.getByRole('button', { name: 'Theme default' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    fireEvent.click(screen.getByRole('button', { name: 'Teal' }))
    expect(useSettingsStore.getState().settings.accent).toBe('teal')
    expect(document.documentElement).toHaveAttribute('data-accent', 'teal')
  })

  it('offers the system cursor and every cursor set, and applies the chosen one', async () => {
    const { playerSettings } = await import('@/lib/api')
    vi.mocked(playerSettings.update).mockClear()
    renderSettings()
    const system = screen.getByRole('button', { name: 'System' })
    expect(system).toHaveAttribute('aria-pressed', 'true')
    for (const name of ['Clean', 'Ink', 'Tabletop']) {
      expect(screen.getByRole('button', { name })).toHaveAttribute('aria-pressed', 'false')
    }
    // Each tile carries its own set, so hovering it previews those cursors.
    expect(screen.getByTestId('settings-cursor-ink')).toHaveAttribute('data-cursor', 'ink')
    expect(screen.getByTestId('settings-cursor-tabletop').querySelector('img')).toHaveAttribute(
      'srcset',
      '/cursors/tabletop/default.png 1x, /cursors/tabletop/default@2x.png 2x',
    )

    fireEvent.click(screen.getByRole('button', { name: 'Tabletop' }))
    expect(useSettingsStore.getState().settings.cursor_style).toBe('tabletop')
    expect(document.documentElement).toHaveAttribute('data-cursor', 'tabletop')
    expect(playerSettings.update).toHaveBeenLastCalledWith(
      'player-1',
      expect.objectContaining({ cursor_style: 'tabletop' }),
    )

    fireEvent.click(system)
    expect(useSettingsStore.getState().settings.cursor_style).toBe('system')
    expect(document.documentElement).not.toHaveAttribute('data-cursor')
  })

  it('keeps the cursor previews on the system cursor under high contrast', () => {
    renderSettings(vi.fn(), { high_contrast: true, cursor_style: 'ink' })
    for (const style of ['system', 'clean', 'ink', 'tabletop']) {
      expect(screen.getByTestId(`settings-cursor-${style}`)).not.toHaveAttribute('data-cursor')
    }
  })

  it.each([
    ['Font', 'opendyslexic', 'font_family', 'data-font', 'Accessibility'],
    ['Density', 'compact', 'density', 'data-density', 'Appearance'],
    ['Hand card size', 'large', 'hand_card_size', 'data-hand-size', 'Appearance'],
    ['Table style', 'felt', 'table_style', 'data-table-style', 'Appearance'],
    ['Table perspective', 'tilted', 'table_perspective', 'data-table-tilt', 'Appearance'],
    ['Color Vision', 'tritanopia', 'color_vision', 'data-cvd', 'Accessibility'],
    ['Animation Speed', 'fast', 'animation_speed', 'data-motion', 'Accessibility'],
  ] as const)(
    'the %s select stores %s and mirrors it on <html>',
    (name, value, key, attr, category) => {
      renderAt(category)
      fireEvent.change(screen.getByRole('combobox', { name }), { target: { value } })
      expect(useSettingsStore.getState().settings[key]).toBe(value)
      expect(document.documentElement).toHaveAttribute(attr, value)
    },
  )

  it('high contrast toggles the contrast attribute', () => {
    renderAt('Accessibility')
    fireEvent.click(screen.getByRole('switch', { name: 'High Contrast' }))
    expect(useSettingsStore.getState().settings.high_contrast).toBe(true)
    expect(document.documentElement).toHaveAttribute('data-contrast', 'high')
  })

  it('animation speed none turns reduce motion on and locks it', () => {
    renderAt('Accessibility')
    fireEvent.change(screen.getByRole('combobox', { name: 'Animation Speed' }), {
      target: { value: 'none' },
    })
    const reduce = screen.getByRole('switch', { name: 'Reduce Motion' })
    expect(reduce).toHaveAttribute('aria-checked', 'true')
    expect(reduce).toBeDisabled()
    expect(document.documentElement).toHaveAttribute('data-motion', 'none')
  })

  it('do not disturb pins the device time zone and enables its window', () => {
    renderAt('Notifications')
    const start = screen.getByLabelText('From')
    expect(start).toBeDisabled()
    fireEvent.click(screen.getByRole('switch', { name: 'Do Not Disturb' }))
    const s = useSettingsStore.getState().settings
    expect(s.dnd_enabled).toBe(true)
    expect(s.time_zone).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone)
    expect(start).not.toBeDisabled()
    fireEvent.change(start, { target: { value: '23:15' } })
    expect(useSettingsStore.getState().settings.dnd_start).toBe('23:15')
  })

  it('hides the game invites option while the flag is off', () => {
    renderAt('Privacy and safety')
    expect(screen.getByRole('combobox', { name: 'Allow DMs' })).toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: 'Game Invites' })).toBeNull()
  })

  it('game invites can be limited to friends', () => {
    flagState.on.add('game-invites-enabled')
    renderAt('Privacy and safety')
    fireEvent.change(screen.getByRole('combobox', { name: 'Game Invites' }), {
      target: { value: 'friends_only' },
    })
    expect(useSettingsStore.getState().settings.allow_game_invites).toBe('friends_only')
  })

  it('the friends entry defaults to the floating button and can move to the header', async () => {
    const { playerSettings } = await import('@/lib/api')
    vi.mocked(playerSettings.update).mockClear()
    renderAt('Appearance')
    const select = screen.getByTestId('settings-friends-entry')
    expect(select).toBe(screen.getByRole('combobox', { name: 'Friends location' }))
    expect(select).toHaveValue('floating')
    fireEvent.change(select, { target: { value: 'header' } })
    expect(useSettingsStore.getState().settings.friends_entry).toBe('header')
    expect(playerSettings.update).toHaveBeenCalledWith(
      'player-1',
      expect.objectContaining({ friends_entry: 'header' }),
    )
  })

  it('says there is no quiet window when start and end match', () => {
    renderAt('Notifications')
    fireEvent.click(screen.getByRole('switch', { name: 'Do Not Disturb' }))
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '22:00' } })
    fireEvent.change(screen.getByLabelText('Until'), { target: { value: '22:00' } })
    expect(screen.getByRole('status')).toHaveTextContent('Start and end are the same time')
  })
})

describe('blocked players', () => {
  it('lists every blocked player from the server after a reload, and unblocks', async () => {
    // A fresh query cache stands for a reload: nothing was blocked in this
    // browser session, the list still comes back.
    mockListBlocks.mockResolvedValueOnce([
      {
        player_id: 'p-bob',
        username: 'bob',
        avatar: defaultAvatarSpec('p-bob'),
        blocked_at: '2026-12-01T00:00:00Z',
      },
      {
        player_id: 'p-eve',
        username: 'eve',
        avatar: defaultAvatarSpec('p-eve'),
        blocked_at: '2026-11-01T00:00:00Z',
      },
    ])
    renderSettings()
    openCategory('Privacy and safety')
    expect(await screen.findByTestId('blocked-player-p-bob')).toHaveTextContent('bob')
    expect(screen.getByTestId('blocked-player-p-eve')).toHaveTextContent('eve')
    expect(mockListBlocks).toHaveBeenCalledWith('player-1')

    // After the unblock the refetch returns the server's new list.
    mockListBlocks.mockResolvedValueOnce([
      {
        player_id: 'p-eve',
        username: 'eve',
        avatar: defaultAvatarSpec('p-eve'),
        blocked_at: '2026-11-01T00:00:00Z',
      },
    ])
    fireEvent.click(screen.getByTestId('unblock-btn-p-bob'))
    await waitFor(() => expect(screen.queryByTestId('blocked-player-p-bob')).toBeNull())
    expect(mockUnblock).toHaveBeenCalledWith('player-1', 'p-bob')
    expect(screen.getByTestId('blocked-player-p-eve')).toBeInTheDocument()
  })

  it('shows the empty state when the server list is empty', async () => {
    renderSettings()
    openCategory('Privacy and safety')
    await waitFor(() => expect(mockListBlocks).toHaveBeenCalled())
    expect(screen.getByText('No blocked players')).toBeInTheDocument()
  })

  it('says when the list failed to load and retries', async () => {
    mockListBlocks.mockRejectedValueOnce(new Error('network'))
    renderSettings()
    openCategory('Privacy and safety')
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "Couldn't load your blocked players.",
    )
    expect(screen.queryByText('No blocked players')).toBeNull()

    mockListBlocks.mockResolvedValueOnce([
      {
        player_id: 'p-bob',
        username: 'bob',
        avatar: defaultAvatarSpec('p-bob'),
        blocked_at: '2026-12-01T00:00:00Z',
      },
    ])
    fireEvent.click(screen.getByTestId('blocked-players-retry'))
    expect(await screen.findByTestId('blocked-player-p-bob')).toBeInTheDocument()
  })
})
