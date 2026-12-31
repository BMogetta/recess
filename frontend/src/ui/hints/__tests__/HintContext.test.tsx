import { render, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { HintsAllowed, useHintsEnabled } from '../HintContext'
import { HintMarker } from '../HintMarker'

function withSetting(on: boolean) {
  useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, show_move_hints: on } })
}

describe('useHintsEnabled', () => {
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('follows the setting outside a session', () => {
    withSetting(true)
    expect(renderHook(() => useHintsEnabled()).result.current).toBe(true)
    withSetting(false)
    expect(renderHook(() => useHintsEnabled()).result.current).toBe(false)
  })

  it('stays off where the session disallows hints (ranked), whatever the setting', () => {
    withSetting(true)
    const wrapper = ({ children }: { children: ReactNode }) => (
      <HintsAllowed allowed={false}>{children}</HintsAllowed>
    )
    expect(renderHook(() => useHintsEnabled(), { wrapper }).result.current).toBe(false)
  })
})

describe('HintMarker', () => {
  it('draws a decorative glyph per kind', () => {
    const { container, rerender } = render(<HintMarker />)
    const badge = container.firstElementChild
    expect(badge).toHaveAttribute('aria-hidden', 'true')
    expect(badge).toHaveTextContent('✓')
    rerender(<HintMarker kind='win' />)
    expect(container.firstElementChild).toHaveTextContent('★')
    rerender(<HintMarker kind='block' />)
    expect(container.firstElementChild).toHaveTextContent('!')
  })
})
