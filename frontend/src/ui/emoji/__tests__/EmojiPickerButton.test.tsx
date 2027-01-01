import { act, fireEvent, render, screen, within } from '@testing-library/react'
import type { ReactNode } from 'react'
import { useRef, useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { i18n } from '@/lib/i18n'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { ToastProvider } from '@/ui/Toast'
import { EmojiPickerButton } from '../EmojiPickerButton'
import { useInsertAtCaret } from '../insertAtCaret'

const { WAVE, WAVE_SKINS, GRIN } = vi.hoisted(() => ({
  WAVE: '\u{1F44B}',
  WAVE_SKINS: {
    light: '\u{1F44B}\u{1F3FB}',
    'medium-light': '\u{1F44B}\u{1F3FC}',
    medium: '\u{1F44B}\u{1F3FD}',
    'medium-dark': '\u{1F44B}\u{1F3FE}',
    dark: '\u{1F44B}\u{1F3FF}',
  } as const,
  GRIN: '\u{1F600}',
}))

// frimousse is replaced by a stand-in: the list offers a wave (which has
// skin tones) and a grin (which has none), rendered the way frimousse does,
// in the picker's current tone.
const rootProps = vi.hoisted(() => ({ last: {} as Record<string, unknown> }))
vi.mock('frimousse', () => {
  type Tone = keyof typeof WAVE_SKINS | 'none'
  const details: Record<string, { emoji: string; skins?: Record<string, string> }> = {
    [WAVE]: { emoji: WAVE, skins: { ...WAVE_SKINS } },
    [GRIN]: { emoji: GRIN },
  }
  for (const toned of Object.values(WAVE_SKINS)) details[toned] = details[WAVE]
  const Root = ({
    children,
    onEmojiSelect,
    skinTone,
    ...props
  }: {
    children: ReactNode
    onEmojiSelect: (e: { emoji: string; label: string }) => void
    skinTone: Tone
  }) => {
    rootProps.last = { skinTone, ...props }
    const wave = skinTone === 'none' ? WAVE : WAVE_SKINS[skinTone]
    return (
      <div>
        {children}
        <button type='button' onClick={() => onEmojiSelect({ emoji: wave, label: 'waving hand' })}>
          waving hand
        </button>
        <button type='button' onClick={() => onEmojiSelect({ emoji: GRIN, label: 'grinning' })}>
          grinning
        </button>
      </div>
    )
  }
  const Pass = ({ children }: { children?: ReactNode }) => <div>{children}</div>
  return {
    EmojiPicker: {
      Root,
      Search: (props: Record<string, unknown>) => <input {...props} />,
      Viewport: Pass,
      Loading: () => null,
      Empty: () => null,
      List: () => null,
    },
    getEmojiDetails: (e: string) => details[e],
  }
})

vi.mock('@tanstack/react-pacer', () => ({
  useDebouncedCallback: (fn: (...args: unknown[]) => unknown) => fn,
}))

vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...actual,
    playerSettings: {
      get: vi.fn(),
      update: vi.fn().mockResolvedValue({ player_id: 'player-1', settings: {}, updated_at: '' }),
    },
  }
})

async function nextFrame() {
  await act(async () => {
    await new Promise(r => requestAnimationFrame(() => r(null)))
  })
}

function Chat() {
  const [text, setText] = useState('hi ')
  const ref = useRef<HTMLInputElement>(null)
  const insert = useInsertAtCaret(ref, text, setText)
  return (
    <>
      <input ref={ref} aria-label='message' value={text} onChange={e => setText(e.target.value)} />
      <EmojiPickerButton onSelect={insert} testId='chat-emoji-btn' />
    </>
  )
}

function renderChat(tone = DEFAULT_SETTINGS.emoji_skin_tone) {
  useSettingsStore.setState({
    settings: { ...DEFAULT_SETTINGS, emoji_skin_tone: tone },
    hydratedFor: 'player-1',
  })
  render(
    <ToastProvider>
      <Chat />
    </ToastProvider>,
  )
  const input = screen.getByRole<HTMLInputElement>('textbox', { name: 'message' })
  input.setSelectionRange(3, 3)
  return input
}

async function openPicker() {
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Insert emoji' }))
  })
  await nextFrame()
  const dialog = screen.getByRole('dialog', { name: 'Emoji picker' })
  // The picker body is a lazy chunk: wait until it has rendered, so tests
  // never read the stand-in's props before it mounts (slow CI runners).
  await within(dialog).findByRole('textbox', {}, { timeout: 5000 })
  return dialog
}

beforeEach(() => {
  localStorage.clear()
  useAppStore.setState({
    player: { id: 'player-1', username: 'alice', role: 'player', is_bot: false, created_at: '' },
  })
})

afterEach(async () => {
  await i18n.changeLanguage('en')
  vi.clearAllMocks()
})

describe('EmojiPickerButton', () => {
  it('loads emoji data from our own origin in the app language', async () => {
    renderChat()
    await openPicker()
    expect(rootProps.last.emojibaseUrl).toMatch(/^\/emojibase\/\d+\.\d+\.\d+$/)
    expect(rootProps.last.locale).toBe('en')
    expect(screen.getByRole('textbox', { name: 'Search emoji' })).toHaveFocus()
  })

  it('searches in Spanish when the app is in Spanish', async () => {
    await i18n.changeLanguage('es')
    renderChat()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Insertar emoji' }))
    })
    expect(
      await screen.findByRole('textbox', { name: 'Buscar emoji' }, { timeout: 5000 }),
    ).toBeInTheDocument()
    expect(rootProps.last.locale).toBe('es')
  })

  it('inserts at the caret, closes and returns focus to the input', async () => {
    const input = renderChat()
    await openPicker()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'grinning' }))
    })
    expect(input.value).toBe(`hi ${GRIN}`)
    expect(screen.queryByRole('dialog', { name: 'Emoji picker' })).toBeNull()
    expect(input).toHaveFocus()
    expect(input.selectionStart).toBe(3 + GRIN.length)
  })

  it('applies the skin tone only to emoji that support a modifier', async () => {
    const input = renderChat('medium')
    await openPicker()
    expect(rootProps.last.skinTone).toBe('medium')
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'waving hand' }))
    })
    expect(input.value).toBe(`hi ${WAVE_SKINS.medium}`)

    await openPicker()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'grinning' }))
    })
    expect(input.value).toBe(`hi ${WAVE_SKINS.medium}${GRIN}`)
  })

  it('persists a skin tone chosen in the picker and re-tones recent emoji', async () => {
    const { playerSettings } = await import('@/lib/api')
    renderChat()
    await openPicker()
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'waving hand' }))
    })

    const panel = await openPicker()
    const recents = within(panel).getByRole('toolbar', { name: 'Recently used' })
    expect(within(recents).getByRole('button', { name: WAVE })).toBeInTheDocument()

    await act(async () => {
      fireEvent.click(within(panel).getByRole('button', { name: 'Dark' }))
    })
    expect(useSettingsStore.getState().settings.emoji_skin_tone).toBe('dark')
    expect(JSON.parse(localStorage.getItem('tf:settings:player-1') ?? '{}').emoji_skin_tone).toBe(
      'dark',
    )
    expect(playerSettings.update).toHaveBeenLastCalledWith(
      'player-1',
      expect.objectContaining({ emoji_skin_tone: 'dark' }),
    )
    expect(within(panel).getByRole('button', { name: 'Dark' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(within(recents).getByRole('button', { name: WAVE_SKINS.dark })).toBeInTheDocument()
  })

  it('moves between skin tones with the arrow keys', async () => {
    renderChat()
    const panel = await openPicker()
    const tones = within(panel).getByRole('toolbar', { name: 'Skin tone' })
    const first = within(tones).getByRole('button', { name: 'Default' })
    expect(first).toHaveAttribute('tabindex', '0')
    first.focus()
    fireEvent.keyDown(first, { key: 'ArrowRight' })
    expect(within(tones).getByRole('button', { name: 'Light' })).toHaveFocus()
    fireEvent.keyDown(document.activeElement as Element, { key: 'End' })
    expect(within(tones).getByRole('button', { name: 'Dark' })).toHaveFocus()
  })

  it('keeps a failed picker load inside the popover and retries it', async () => {
    // Fresh modules: the shared panel chunk is already loaded by earlier tests.
    vi.resetModules()
    vi.doMock('../EmojiPickerPanel', () => {
      throw new Error('chunk missing')
    })
    const { EmojiPickerButton: FreshButton } = await import('../EmojiPickerButton')
    // React reports the caught error.
    const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
    render(<FreshButton onSelect={() => {}} testId='emoji' />)
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Insert emoji' }))
    })
    const panel = await screen.findByRole('dialog', { name: 'Emoji picker' })
    expect(await within(panel).findByRole('alert')).toHaveTextContent(
      'Could not load the emoji picker.',
    )

    vi.doUnmock('../EmojiPickerPanel')
    await act(async () => {
      fireEvent.click(within(panel).getByRole('button', { name: 'Try Again' }))
    })
    expect(await within(panel).findByRole('textbox', { name: 'Search emoji' })).toBeInTheDocument()
    consoleError.mockRestore()
    vi.resetModules()
  })
})
