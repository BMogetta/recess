import { createFileRoute, redirect } from '@tanstack/react-router'
import {
  PREVIEW_LANGS,
  PREVIEW_THEMES,
  type PreviewLang,
  type PreviewTheme,
} from '@/features/devtools/games-preview/options'
import {
  LOBBY_SCENARIOS,
  type LobbyScenario,
  type PagePreviewSelection,
  PREVIEW_PAGES,
  type PreviewPage,
  ROOM_SCENARIOS,
  type RoomScenario,
} from '@/features/devtools/page-preview/options'
import { PagePreview } from '@/features/devtools/page-preview/PagePreview'
import { i18n } from '@/lib/i18n'

function pick<T extends string>(options: readonly T[], value: unknown, fallback: T): T {
  return options.includes(value as T) ? (value as T) : fallback
}

export const Route = createFileRoute('/dev/preview')({
  beforeLoad: () => {
    if (!import.meta.env.DEV) {
      throw redirect({ to: '/' })
    }
  },
  validateSearch: (search: Record<string, unknown>): PagePreviewSelection => ({
    page: pick<PreviewPage>(PREVIEW_PAGES, search.page, 'lobby'),
    theme: pick<PreviewTheme>(PREVIEW_THEMES, search.theme, 'dark'),
    room: pick<RoomScenario>(ROOM_SCENARIOS, search.room, 'host'),
    lobby: pick<LobbyScenario>(LOBBY_SCENARIOS, search.lobby, 'default'),
    lang: pick<PreviewLang>(PREVIEW_LANGS, search.lang, 'en'),
  }),
  // Locales other than English load on demand; have the one the URL asks
  // for ready before the preview mounts, so it switches in one step.
  loaderDeps: ({ search }) => ({ lang: search.lang }),
  loader: ({ deps }) => (deps.lang ? i18n.loadLanguages(deps.lang) : undefined),
  component: PagePreviewRoute,
})

function PagePreviewRoute() {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <PagePreview
      {...search}
      onChange={next => navigate({ search: prev => ({ ...prev, ...next }), replace: true })}
    />
  )
}
