import { renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { Flags } from '@/lib/flags'
import { useChatEnabled } from '../useChatEnabled'

const sdk = vi.hoisted(() => ({ flagsReady: true, flags: {} as Record<string, boolean> }))

vi.mock('@unleash/proxy-client-react', () => ({
  useFlagsStatus: () => ({ flagsReady: sdk.flagsReady }),
  useFlag: (name: string) => sdk.flags[name] ?? false,
}))

describe('useChatEnabled', () => {
  beforeEach(() => {
    sdk.flagsReady = true
    sdk.flags = {}
  })

  it('is on before the first flag load, so the input never flashes paused', () => {
    sdk.flagsReady = false
    expect(renderHook(() => useChatEnabled()).result.current).toBe(true)
  })

  it('follows chat-enabled once flags load', () => {
    sdk.flags = { [Flags.ChatEnabled]: true }
    expect(renderHook(() => useChatEnabled()).result.current).toBe(true)
    sdk.flags = { [Flags.ChatEnabled]: false }
    expect(renderHook(() => useChatEnabled()).result.current).toBe(false)
  })

  it('stays on under maintenance, where the global banner explains failed sends', () => {
    sdk.flags = { [Flags.ChatEnabled]: false, [Flags.MaintenanceMode]: true }
    expect(renderHook(() => useChatEnabled()).result.current).toBe(true)
  })
})
