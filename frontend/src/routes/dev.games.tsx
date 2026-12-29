import { createFileRoute, redirect } from '@tanstack/react-router'
import {
  PREVIEW_GAMES,
  PREVIEW_SCENARIOS,
  type PreviewGame,
  type PreviewScenario,
} from '@/features/devtools/games-preview/fixtures'
import {
  GamesPreview,
  type GamesPreviewSelection,
  PREVIEW_THEMES,
  type PreviewTheme,
} from '@/features/devtools/games-preview/GamesPreview'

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
    game: pick<PreviewGame>(PREVIEW_GAMES, search.game, 'rootaccess'),
    scenario: pick<PreviewScenario>(PREVIEW_SCENARIOS, search.scenario, 'myTurn'),
    theme: pick<PreviewTheme>(PREVIEW_THEMES, search.theme, 'dark'),
  }),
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
