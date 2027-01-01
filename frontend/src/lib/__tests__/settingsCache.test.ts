import { beforeEach, describe, expect, it } from 'vitest'
import { DEFAULT_SETTINGS } from '@/lib/api'
import {
  clearCachedSettings,
  loadCachedSettings,
  saveCachedSettings,
  settingsCacheKey,
} from '../settingsCache'

describe('settings cache', () => {
  beforeEach(() => localStorage.clear())

  it('keeps one map per player', () => {
    saveCachedSettings('p-ana', { ...DEFAULT_SETTINGS, language: 'es' })
    saveCachedSettings('p-bo', { ...DEFAULT_SETTINGS, language: 'en' })
    expect(loadCachedSettings('p-ana')?.language).toBe('es')
    expect(loadCachedSettings('p-bo')?.language).toBe('en')
    expect(loadCachedSettings('p-cy')).toBeNull()
  })

  it('never reads the map cached before it was kept per player', () => {
    localStorage.setItem('tf:settings', JSON.stringify({ ...DEFAULT_SETTINGS, language: 'es' }))
    expect(loadCachedSettings('p-bo')).toBeNull()
    expect(localStorage.getItem('tf:settings')).toBeNull()
  })

  it('clears every player map and leaves other keys alone', () => {
    saveCachedSettings('p-ana', DEFAULT_SETTINGS)
    saveCachedSettings('p-bo', DEFAULT_SETTINGS)
    localStorage.setItem('tf:settings', '{}')
    localStorage.setItem('tf:other', 'kept')
    clearCachedSettings()
    expect(localStorage.getItem(settingsCacheKey('p-ana'))).toBeNull()
    expect(localStorage.getItem(settingsCacheKey('p-bo'))).toBeNull()
    expect(localStorage.getItem('tf:settings')).toBeNull()
    expect(localStorage.getItem('tf:other')).toBe('kept')
  })

  it('reads nothing from a corrupt entry', () => {
    localStorage.setItem(settingsCacheKey('p-ana'), '{not json')
    expect(loadCachedSettings('p-ana')).toBeNull()
  })
})
