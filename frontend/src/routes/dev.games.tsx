import { createFileRoute, redirect } from '@tanstack/react-router'
import { GamesPreview } from '@/features/devtools/games-preview/GamesPreview'
import {
  type GamesPreviewSelection,
  PREVIEW_FRAMES,
  PREVIEW_LANGS,
  PREVIEW_SCENARIOS,
  PREVIEW_THEMES,
  PREVIEW_VIEWS,
  type PreviewFrame,
  type PreviewLang,
  type PreviewScenario,
  type PreviewTheme,
  type PreviewView,
} from '@/features/devtools/games-preview/options'
import { i18n } from '@/lib/i18n'

function pick<T extends string>(options: readonly T[], value: unknown, fallback: T): T {
  return options.includes(value as T) ? (value as T) : fallback
}

export const Route = createFileRoute('/dev/games')({
  beforeLoad: () => {
    if (!import.meta.env.DEV) {
      throw redirect({ to: '/' })
    }
  },
  validateSearch: (search: Record<string, unknown>): GamesPreviewSelection => ({
    game: pick<PreviewView>(PREVIEW_VIEWS, search.game, 'rootaccess'),
    scenario: pick<PreviewScenario>(PREVIEW_SCENARIOS, search.scenario, 'myTurn'),
    theme: pick<PreviewTheme>(PREVIEW_THEMES, search.theme, 'dark'),
    // Optional: absent keeps the URL clean and the current language.
    ...(PREVIEW_FRAMES.includes(search.frame as PreviewFrame)
      ? { frame: search.frame as PreviewFrame }
      : {}),
    ...(PREVIEW_LANGS.includes(search.lang as PreviewLang)
      ? { lang: search.lang as PreviewLang }
      : {}),
  }),
  // Locales other than English load on demand; have the one the URL asks
  // for ready before the preview mounts, so it switches in one step.
  loaderDeps: ({ search }) => ({ lang: search.lang }),
  loader: ({ deps }) => (deps.lang ? i18n.loadLanguages(deps.lang) : undefined),
  component: GamesPreviewRoute,
})

function GamesPreviewRoute() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <GamesPreview
      {...search}
      onChange={next => navigate({ search: prev => ({ ...prev, ...next }), replace: true })}
    />
  )
}
