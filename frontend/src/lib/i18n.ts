import i18n, { type BackendModule, type ResourceKey } from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from '@/locales/en.json' with { type: 'json' }

// Flat namespace — all keys live under the "translation" default namespace.
// Keys are grouped by section in the JSON (common.*, settings.*, lobby.*, etc.)
// and accessed as t('settings.title'), t('game.yourTurn'), etc.

// English is the start language and the fallback, so it ships in the entry
// bundle. Every other locale is its own chunk, fetched the first time it is
// needed: i18next switches only once the bundle has loaded, so the page
// never shows raw keys while it downloads.
const LAZY_LOCALES: Record<string, () => Promise<{ default: ResourceKey }>> = {
  es: () => import('@/locales/es.json'),
}

const lazyLocales: BackendModule = {
  type: 'backend',
  init() {},
  read(language, _namespace, callback) {
    const load = LAZY_LOCALES[language]
    if (!load) {
      // No such locale: i18next falls back to English.
      callback(null, {})
      return
    }
    load().then(
      module => callback(null, module.default),
      // `true` asks i18next to retry with backoff and, if every retry fails,
      // to leave the locale loadable on the next switch instead of giving up.
      (err: unknown) => callback(err instanceof Error ? err : new Error(String(err)), true),
    )
  },
}

i18n
  .use(lazyLocales)
  .use(initReactI18next)
  .init({
    resources: {
      en: { translation: en },
    },
    // Bundled English plus the backend for the rest.
    partialBundledLanguages: true,
    lng: 'en',
    fallbackLng: 'en',
    interpolation: {
      escapeValue: false, // React already escapes
    },
  })

export { i18n }
