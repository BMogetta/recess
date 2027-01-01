import { HotkeyManager } from '@tanstack/react-hotkeys'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HotkeysRoot } from '@/features/shortcuts/HotkeysRoot'
import { DEFAULT_SETTINGS, type PlayerSettingMap } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { NotepadRow, useTableNotepad } from '@/ui/notepad'
import { NotepadButton } from '../NotepadButton'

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

interface HarnessProps {
  sessionId?: string
  ended?: boolean
  enabled?: boolean
}

function Harness({ sessionId = 's1', ended = false, enabled = true }: HarnessProps) {
  const notepad = useTableNotepad({ sessionId, ended, enabled })
  return (
    <>
      {notepad.enabled && <NotepadButton notepad={notepad} />}
      <NotepadRow notepad={notepad}>
        <button type='button'>board</button>
      </NotepadRow>
    </>
  )
}

function renderScreen(props: HarnessProps = {}, settings: Partial<PlayerSettingMap> = {}) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, ...settings }, hydratedFor: 'p1' })
  const ui = (p: HarnessProps) => (
    <HotkeysRoot>
      <Harness {...p} />
    </HotkeysRoot>
  )
  const view = render(ui(props))
  return { ...view, rerenderWith: (p: HarnessProps) => view.rerender(ui(p)) }
}

beforeEach(() => localStorage.clear())
afterEach(() => HotkeyManager.resetInstance())

describe('table notepad', () => {
  it('opens beside the board with focus in the field and closes back to the toggle', async () => {
    const user = userEvent.setup()
    renderScreen()
    const toggle = screen.getByRole('button', { name: 'Notes' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(toggle).toHaveAttribute('title', 'Notes (N)')
    await user.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')
    const panel = screen.getByRole('complementary', { name: 'Notes' })
    expect(toggle).toHaveAttribute('aria-controls', panel.id)
    expect(screen.getByRole('textbox', { name: 'Notes' })).toHaveFocus()
    // The board stays in the page next to it, not under an overlay.
    expect(screen.getByRole('button', { name: 'board' })).toBeVisible()
    await user.keyboard('{Escape}')
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
    expect(toggle).toHaveFocus()
  })

  it('toggles with N, but N typed in the notes stays text', async () => {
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
    renderScreen({}, { hotkeys: { 'global.notepad': 'J' } })
    await user.keyboard('n')
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
    await user.keyboard('j')
    expect(screen.getByTestId('notepad')).toBeInTheDocument()
  })

  it('keeps the notes of the session on the device across a reload', async () => {
    const user = userEvent.setup()
    const first = renderScreen()
    await user.click(screen.getByRole('button', { name: 'Notes' }))
    await user.type(screen.getByRole('textbox', { name: 'Notes' }), 'opponent holds the 7')
    first.unmount()
    HotkeyManager.resetInstance()

    renderScreen()
    await user.click(screen.getByRole('button', { name: 'Notes' }))
    expect(screen.getByRole('textbox', { name: 'Notes' })).toHaveValue('opponent holds the 7')
  })

  it('shows the notes of the new session after a rematch', async () => {
    const user = userEvent.setup()
    localStorage.setItem(
      'recess:notepad:s2',
      JSON.stringify({ text: 'second game', updatedAt: Date.now() }),
    )
    const view = renderScreen()
    await user.click(screen.getByRole('button', { name: 'Notes' }))
    await user.type(screen.getByRole('textbox', { name: 'Notes' }), 'first game')
    view.rerenderWith({ sessionId: 's2' })
    expect(screen.getByRole('textbox', { name: 'Notes' })).toHaveValue('second game')
  })

  it('drops the stored notes when the session ends but keeps them on screen', async () => {
    const user = userEvent.setup()
    const view = renderScreen()
    await user.click(screen.getByRole('button', { name: 'Notes' }))
    await user.type(screen.getByRole('textbox', { name: 'Notes' }), 'seen: 3 guards')
    expect(localStorage.getItem('recess:notepad:s1')).not.toBeNull()
    view.rerenderWith({ ended: true })
    expect(localStorage.getItem('recess:notepad:s1')).toBeNull()
    expect(screen.getByRole('textbox', { name: 'Notes' })).toHaveValue('seen: 3 guards')
    expect(screen.getByText(/no longer kept/)).toBeInTheDocument()
    await user.type(screen.getByRole('textbox', { name: 'Notes' }), '!')
    expect(localStorage.getItem('recess:notepad:s1')).toBeNull()
  })

  it('hides while the board is not on screen', async () => {
    const user = userEvent.setup()
    const view = renderScreen()
    await user.click(screen.getByRole('button', { name: 'Notes' }))
    view.rerenderWith({ enabled: false })
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Notes' })).not.toBeInTheDocument()
    await user.keyboard('n')
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
    // Back from the pause, it stays closed until the player opens it.
    view.rerenderWith({ enabled: true })
    expect(screen.queryByTestId('notepad')).not.toBeInTheDocument()
  })

  it('leaves Escape outside the notepad to the game', async () => {
    const user = userEvent.setup()
    renderScreen()
    await user.click(screen.getByRole('button', { name: 'Notes' }))
    await user.click(screen.getByRole('button', { name: 'board' }))
    await user.keyboard('{Escape}')
    expect(screen.getByTestId('notepad')).toBeInTheDocument()
  })
})
