import { act, render, renderHook, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import { useSettingsStore } from '@/stores/settingsStore'
import { HandSortMenu } from '../HandSortMenu'
import type { HandSortMode } from '../handOrder'
import type { CardEntry } from '../types'
import { useHandOrder } from '../useHandOrder'

vi.mock('@/lib/api', async importOriginal => {
  const actual = await importOriginal<typeof import('@/lib/api')>()
  return { ...actual, playerSettings: { ...actual.playerSettings, update: vi.fn() } }
})

const hand: CardEntry<number>[] = [3, 1, 2].map((v, i) => ({ id: `c${i}`, data: v }))
const keys = { value: (v: number) => [v] }
const modes: HandSortMode[] = ['drawn', 'value', 'manual']
const ids = (es: CardEntry<number>[]) => es.map(e => e.id)

describe('useHandOrder', () => {
  afterEach(() => useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS } }))

  it('applies the sort stored for this game and ignores modes it does not offer', () => {
    useSettingsStore.setState({
      settings: { ...DEFAULT_SETTINGS, hand_sort: { demo: 'value', other: 'drawn' } },
    })
    expect(
      ids(renderHook(() => useHandOrder('demo', hand, keys, modes)).result.current.cards),
    ).toEqual(['c1', 'c2', 'c0'])
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, hand_sort: { demo: 'suit' } } })
    expect(renderHook(() => useHandOrder('demo', hand, keys, modes)).result.current.mode).toBe(
      'drawn',
    )
  })

  it('remembers a chosen sort per game, keeping other games', () => {
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, hand_sort: { other: 'value' } } })
    const { result } = renderHook(() => useHandOrder('demo', hand, keys, modes))
    act(() => result.current.setMode('value'))
    expect(useSettingsStore.getState().settings.hand_sort).toEqual({
      other: 'value',
      demo: 'value',
    })
    expect(ids(result.current.cards)).toEqual(['c1', 'c2', 'c0'])
  })

  it('reordering overrides the sort for this table only; picking a sort drops it', () => {
    useSettingsStore.setState({ settings: { ...DEFAULT_SETTINGS, hand_sort: { demo: 'value' } } })
    const { result } = renderHook(() => useHandOrder('demo', hand, keys, modes))
    act(() => result.current.reorder('c0', 0))
    expect(result.current.mode).toBe('manual')
    expect(ids(result.current.cards)).toEqual(['c0', 'c1', 'c2'])
    expect(useSettingsStore.getState().settings.hand_sort).toEqual({ demo: 'value' })
    act(() => result.current.setMode('value'))
    expect(result.current.mode).toBe('value')
    expect(ids(result.current.cards)).toEqual(['c1', 'c2', 'c0'])
  })
})

describe('HandSortMenu', () => {
  it('names the current order and reports the picked one', async () => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    render(<HandSortMenu mode='drawn' modes={modes} onChange={onChange} />)
    const trigger = screen.getByRole('button', { name: 'Sort hand: As drawn' })
    await user.click(trigger)
    expect(screen.getByRole('menuitem', { name: /As drawn.*current/ })).toBeInTheDocument()
    await user.click(screen.getByRole('menuitem', { name: 'By value' }))
    expect(onChange).toHaveBeenCalledWith('value')
  })
})
