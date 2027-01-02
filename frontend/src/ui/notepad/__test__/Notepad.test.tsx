import { HotkeyManager } from '@tanstack/react-hotkeys'
import { act, fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HotkeysRoot } from '@/features/shortcuts/HotkeysRoot'
import { DEFAULT_SETTINGS, type PlayerSettingMap } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { pointer } from '@/test/pointer'
import { initialNotepadState, NotepadButton, NotepadDock, useNotepad } from '@/ui/notepad'
import { MODE_KEY, NOTE_KEY, WINDOW_KEY } from '../storage'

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

function Screen({ children }: { children?: ReactNode }) {
  return (
    <HotkeysRoot>
      <NotepadButton className='nav-btn' />
      <NotepadDock>{children ?? <button type='button'>board</button>}</NotepadDock>
    </HotkeysRoot>
  )
}

function renderScreen(settings: Partial<PlayerSettingMap> = {}, children?: ReactNode) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...settings }, hydratedFor: 'p1' })
  return render(<Screen>{children}</Screen>)
}

/** A page load: the store starts again from what the device kept. */
function reload() {
  HotkeyManager.resetInstance()
  useNotepad.setState(initialNotepadState())
}

function setViewport(width: number, height: number) {
  for (const [prop, value] of [
    ['clientWidth', width],
    ['clientHeight', height],
  ] as const) {
    Object.defineProperty(document.documentElement, prop, { value, configurable: true })
  }
}

const toggle = () => screen.getByRole('button', { name: /^Notes/ })

beforeEach(() => {
  localStorage.clear()
  setViewport(1280, 800)
  useNotepad.setState(initialNotepadState())
})
afterEach(() => {
  HotkeyManager.resetInstance()
  setViewport(0, 0)
  vi.unstubAllGlobals()
})

describe('notepad', () => {
  it('opens docked beside the page with focus in the field and closes back to the toggle', async () => {
    const user = userEvent.setup()
    renderScreen()
    expect(toggle()).toHaveAttribute('aria-expanded', 'false')
    expect(toggle()).toHaveAttribute('title', 'Notes (N)')
    await user.click(toggle())
    expect(toggle()).toHaveAttribute('aria-expanded', 'true')
    const panel = screen.getByRole('complementary', { name: 'Notes' })
    expect(panel).toHaveAttribute('data-mode', 'pinned')
    expect(toggle()).toHaveAttribute('aria-controls', panel.id)
    expect(screen.getByRole('textbox', { name: 'Notes' })).toHaveFocus()
    expect(screen.getByText(/Kept only on this device/)).toBeInTheDocument()
    // The page stays next to it, not under an overlay.
    expect(screen.getByRole('button', { name: 'board' })).toBeVisible()
    await user.keyboard('{Escape}')
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
    expect(toggle()).toHaveFocus()
  })

  it('toggles with N, but N typed in the note stays text', async () => {
    const user = userEvent.setup()
    renderScreen()
    await user.keyboard('n')
    const field = screen.getByRole('textbox', { name: 'Notes' })
    await user.keyboard('no trumps')
    expect(field).toHaveValue('no trumps')
    await user.click(screen.getByRole('button', { name: 'board' }))
    await user.keyboard('n')
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
  })

  it('follows a rebound key', async () => {
    const user = userEvent.setup()
    renderScreen({ hotkeys: { 'global.notepad': 'J' } })
    await user.keyboard('n')
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
    await user.keyboard('j')
    expect(screen.getByTestId('notepad')).toBeInTheDocument()
  })

  it('keeps one note on the device across reloads and marks the toggle while it has text', async () => {
    const user = userEvent.setup()
    const first = renderScreen()
    expect(screen.queryByTestId('notepad-dot')).toBeNull()
    await user.click(toggle())
    await user.type(screen.getByRole('textbox', { name: 'Notes' }), 'opponent holds the 7')
    expect(localStorage.getItem(NOTE_KEY)).toBe('opponent holds the 7')
    expect(screen.getByRole('button', { name: 'Notes (has text)' })).toBeInTheDocument()
    expect(screen.getByTestId('notepad-dot')).toBeInTheDocument()
    first.unmount()

    reload()
    renderScreen()
    // Open state is not kept; the note is.
    expect(screen.queryByTestId('notepad')).toBeNull()
    await user.click(toggle())
    expect(screen.getByRole('textbox', { name: 'Notes' })).toHaveValue('opponent holds the 7')
    await user.clear(screen.getByRole('textbox', { name: 'Notes' }))
    expect(localStorage.getItem(NOTE_KEY)).toBeNull()
    expect(screen.queryByTestId('notepad-dot')).toBeNull()
  })

  it('drops the notes the per-session notepad left behind', () => {
    localStorage.setItem('recess:notepad:s1', JSON.stringify({ text: 'old', updatedAt: 1 }))
    localStorage.setItem('recess:other', 'kept')
    reload()
    expect(localStorage.getItem('recess:notepad:s1')).toBeNull()
    expect(localStorage.getItem('recess:other')).toBe('kept')
  })

  it('switches between pinned and floating with the pin toggle and remembers the mode', async () => {
    const user = userEvent.setup()
    const first = renderScreen()
    await user.click(toggle())
    const pin = screen.getByRole('button', { name: 'Pin notes to the side' })
    expect(pin).toHaveAttribute('aria-pressed', 'true')
    await user.click(pin)
    const panel = screen.getByTestId('notepad')
    expect(panel).toHaveAttribute('data-mode', 'floating')
    // Focus follows the toggle to the moved panel.
    const floatingPin = screen.getByRole('button', { name: 'Pin notes to the side' })
    expect(floatingPin).toHaveAttribute('aria-pressed', 'false')
    expect(floatingPin).toHaveFocus()
    expect(localStorage.getItem(MODE_KEY)).toBe('"floating"')
    // First open: below the navbar at the right edge.
    expect(panel.style.left).toBe(`${1280 - 320 - 16}px`)
    expect(panel.style.top).toBe('80px')

    // Arrow keys on the move handle move it, Shift + arrows resize it.
    const move = screen.getByRole('button', { name: /^Move notes window/ })
    fireEvent.keyDown(move, { key: 'ArrowLeft' })
    fireEvent.keyDown(move, { key: 'ArrowDown', shiftKey: true })
    expect(panel.style.left).toBe(`${1280 - 320 - 32}px`)
    expect(panel.style.height).toBe('376px')

    // Closing sends it to the navbar; reopening brings it back where it was.
    await user.click(screen.getByRole('button', { name: 'Close notes' }))
    expect(screen.queryByTestId('notepad')).toBeNull()
    await user.click(toggle())
    expect(screen.getByTestId('notepad').style.left).toBe(`${1280 - 320 - 32}px`)
    first.unmount()

    reload()
    renderScreen()
    await user.click(toggle())
    const restored = screen.getByTestId('notepad')
    expect(restored).toHaveAttribute('data-mode', 'floating')
    expect(restored.style.height).toBe('376px')
    expect(JSON.parse(localStorage.getItem(WINDOW_KEY) ?? 'null')).toMatchObject({ height: 376 })

    await user.click(screen.getByRole('button', { name: 'Pin notes to the side' }))
    expect(screen.getByTestId('notepad')).toHaveAttribute('data-mode', 'pinned')
    expect(localStorage.getItem(MODE_KEY)).toBe('"pinned"')
  })

  it('drags the floating window by its title bar, not from its buttons', async () => {
    const user = userEvent.setup()
    localStorage.setItem(MODE_KEY, '"floating"')
    reload()
    renderScreen()
    await user.click(toggle())
    const panel = screen.getByTestId('notepad')
    const head = screen.getByTestId('notepad-head')
    pointer('pointerDown', head, 1000, 90)
    pointer('pointerMove', head, 600, 190)
    pointer('pointerUp', head, 600, 190)
    expect(panel.style.left).toBe(`${1280 - 320 - 16 - 400}px`)
    expect(panel.style.top).toBe('180px')
    pointer('pointerDown', screen.getByRole('button', { name: 'Close notes' }), 0, 0)
    pointer('pointerMove', head, 100, 100)
    expect(panel.style.top).toBe('180px')
  })

  it('only docks below 768px', async () => {
    vi.stubGlobal(
      'matchMedia',
      (query: string) =>
        ({
          matches: query === '(max-width: 768px)',
          addEventListener: () => {},
          removeEventListener: () => {},
        }) as unknown as MediaQueryList,
    )
    localStorage.setItem(MODE_KEY, '"floating"')
    reload()
    const user = userEvent.setup()
    renderScreen()
    await user.click(toggle())
    expect(screen.getByTestId('notepad')).toHaveAttribute('data-mode', 'pinned')
    expect(screen.queryByRole('button', { name: 'Pin notes to the side' })).toBeNull()
    // The stored mode is left for wider screens.
    expect(localStorage.getItem(MODE_KEY)).toBe('"floating"')
  })

  it('leaves Escape outside the notepad to the page', async () => {
    const user = userEvent.setup()
    renderScreen()
    await user.click(toggle())
    await user.click(screen.getByRole('button', { name: 'board' }))
    await user.keyboard('{Escape}')
    expect(screen.getByTestId('notepad')).toBeInTheDocument()
  })

  it('stays open when the page under it changes', async () => {
    const user = userEvent.setup()
    const view = renderScreen()
    await user.click(toggle())
    view.rerender(
      <Screen>
        <p>another page</p>
      </Screen>,
    )
    expect(screen.getByText('another page')).toBeInTheDocument()
    expect(screen.getByTestId('notepad')).toBeInTheDocument()
  })

  it('lets a nested dock take the docked panel over while it is mounted', async () => {
    const user = userEvent.setup()
    const view = renderScreen(
      {},
      <NotepadDock>
        <p>stage</p>
      </NotepadDock>,
    )
    await user.click(toggle())
    const panels = screen.getAllByTestId('notepad')
    expect(panels).toHaveLength(1)
    expect(panels[0].parentElement).toBe(screen.getByText('stage').parentElement)
    view.rerender(<Screen />)
    await act(async () => {})
    expect(screen.getAllByTestId('notepad')).toHaveLength(1)
    expect(screen.getByTestId('notepad').parentElement).toBe(
      screen.getByRole('button', { name: 'board' }).parentElement,
    )
  })
})
