import { afterEach, describe, expect, it, vi } from 'vitest'

// The test setup preloads Spanish into the shared instance; a fresh module
// shows what the app gets at boot.
async function freshI18n() {
  vi.resetModules()
  return (await import('@/lib/i18n')).i18n
}

afterEach(() => {
  vi.resetModules()
})

describe('i18n locale loading', () => {
  it('starts in English with only English loaded', async () => {
    const i18n = await freshI18n()
    expect(i18n.language).toBe('en')
    expect(i18n.hasResourceBundle('en', 'translation')).toBe(true)
    expect(i18n.hasResourceBundle('es', 'translation')).toBe(false)
    expect(i18n.t('common.save')).toBe('Save')
  })

  it('switches to Spanish only once its bundle has loaded', async () => {
    const i18n = await freshI18n()
    const switching = i18n.changeLanguage('es')
    // Still English while the chunk loads: never raw keys, never half a switch.
    expect(i18n.language).toBe('en')
    expect(i18n.t('common.save')).toBe('Save')
    await switching
    expect(i18n.language).toBe('es')
    expect(i18n.hasResourceBundle('es', 'translation')).toBe(true)
    expect(i18n.t('common.save')).toBe('Guardar')
  })

  it('keeps the last requested language when switches overlap', async () => {
    const i18n = await freshI18n()
    const toSpanish = i18n.changeLanguage('es')
    const backToEnglish = i18n.changeLanguage('en')
    await Promise.all([toSpanish, backToEnglish])
    expect(i18n.language).toBe('en')
  })

  it('falls back to English for a locale it does not have', async () => {
    const i18n = await freshI18n()
    await i18n.changeLanguage('fr')
    expect(i18n.t('common.save')).toBe('Save')
  })
})
