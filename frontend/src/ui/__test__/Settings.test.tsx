import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { applyPreferences } from '@/lib/preferences'
import { applySkin, SKINS } from '@/lib/skins'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { Settings } from '../Settings'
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
    playerSettings: {
      get: vi.fn(),
      update: vi.fn().mockResolvedValue({ player_id: 'p1', settings: {}, updated_at: '' }),
    },
  }
})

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

function renderSettings(onClose = vi.fn()) {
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
    settings: { ...DEFAULT_SETTINGS },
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

beforeEach(() => {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } })
  localStorage.clear()
})

afterEach(() => {
  flagState.on.clear()
  vi.clearAllMocks()
})

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

describe('Settings rendering', () => {
  it('renders the settings title', () => {
    renderSettings()
    expect(screen.getByText('Settings')).toBeInTheDocument()
  })

  it('renders all section headings', () => {
    renderSettings()
    expect(screen.getByText('Appearance')).toBeInTheDocument()
    expect(screen.getByText('Gameplay')).toBeInTheDocument()
    // 'Notifications' appears as both section heading and volume label.
    const notifHeadings = screen.getAllByText('Notifications')
    expect(notifHeadings.length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Sound')).toBeInTheDocument()
    expect(screen.getByText('Social')).toBeInTheDocument()
  })

  it('calls onClose when close button is clicked', () => {
    const onClose = vi.fn()
    renderSettings(onClose)
    fireEvent.click(screen.getByText('✕'))
    expect(onClose).toHaveBeenCalledOnce()
  })
})

// ---------------------------------------------------------------------------
// Skin controls
// ---------------------------------------------------------------------------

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
    renderSettings()
    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    expect(toggle).toHaveAttribute('aria-checked', 'true')
  })

  it('optimistically updates store on click', () => {
    renderSettings()
    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    fireEvent.click(toggle)
    expect(useSettingsStore.getState().settings.show_move_hints).toBe(false)
  })

  it('reflects updated state after click', () => {
    renderSettings()
    const toggle = screen.getByRole('switch', { name: 'Confirm Move' })
    // Default is false — click should enable it.
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-checked', 'true')
  })

  it('mute all toggle updates store', () => {
    renderSettings()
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
    renderSettings()
    const select = screen.getByDisplayValue('Medium')
    expect(select).toBeInTheDocument()
  })

  it('optimistically updates store on change', () => {
    renderSettings()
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
    renderSettings()
    const slider = screen.getByRole('slider', { name: 'Master Volume volume' })
    expect(slider).toBeInTheDocument()
  })

  it('volume slider is interactive', () => {
    renderSettings()
    const slider = screen.getByRole('slider', { name: 'Master Volume volume' })
    expect(slider).not.toBeDisabled()
    fireEvent.change(slider, { target: { value: '0.5' } })
    expect(useSettingsStore.getState().settings.volume_master).toBe(0.5)
  })
})

// ---------------------------------------------------------------------------
// localStorage cache
// ---------------------------------------------------------------------------

describe('localStorage cache', () => {
  it('writes to localStorage on setting change', () => {
    renderSettings()
    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    fireEvent.click(toggle)

    const cached = localStorage.getItem('tf:settings')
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
    renderSettings()

    const toggle = screen.getByRole('switch', { name: 'Show Move Hints' })
    await act(async () => {
      fireEvent.click(toggle)
    })

    expect(playerSettings.update).toHaveBeenCalledOnce()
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

  it.each([
    ['Font', 'opendyslexic', 'font_family', 'data-font'],
    ['Density', 'compact', 'density', 'data-density'],
    ['Color Vision', 'tritanopia', 'color_vision', 'data-cvd'],
    ['Animation Speed', 'fast', 'animation_speed', 'data-motion'],
  ] as const)('the %s select stores %s and mirrors it on <html>', (name, value, key, attr) => {
    renderSettings()
    fireEvent.change(screen.getByRole('combobox', { name }), { target: { value } })
    expect(useSettingsStore.getState().settings[key]).toBe(value)
    expect(document.documentElement).toHaveAttribute(attr, value)
  })

  it('high contrast toggles the contrast attribute', () => {
    renderSettings()
    fireEvent.click(screen.getByRole('switch', { name: 'High Contrast' }))
    expect(useSettingsStore.getState().settings.high_contrast).toBe(true)
    expect(document.documentElement).toHaveAttribute('data-contrast', 'high')
  })

  it('animation speed none turns reduce motion on and locks it', () => {
    renderSettings()
    fireEvent.change(screen.getByRole('combobox', { name: 'Animation Speed' }), {
      target: { value: 'none' },
    })
    const reduce = screen.getByRole('switch', { name: 'Reduce Motion' })
    expect(reduce).toHaveAttribute('aria-checked', 'true')
    expect(reduce).toBeDisabled()
    expect(document.documentElement).toHaveAttribute('data-motion', 'none')
  })

  it('do not disturb pins the device time zone and enables its window', () => {
    renderSettings()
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
    renderSettings()
    expect(screen.queryByRole('combobox', { name: 'Game Invites' })).toBeNull()
  })

  it('game invites can be limited to friends', () => {
    flagState.on.add('game-invites-enabled')
    renderSettings()
    fireEvent.change(screen.getByRole('combobox', { name: 'Game Invites' }), {
      target: { value: 'friends_only' },
    })
    expect(useSettingsStore.getState().settings.allow_game_invites).toBe('friends_only')
  })

  it('says there is no quiet window when start and end match', () => {
    renderSettings()
    fireEvent.click(screen.getByRole('switch', { name: 'Do Not Disturb' }))
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '22:00' } })
    fireEvent.change(screen.getByLabelText('Until'), { target: { value: '22:00' } })
    expect(screen.getByRole('status')).toHaveTextContent('Start and end are the same time')
  })
})
