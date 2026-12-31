import { createFileRoute, redirect } from '@tanstack/react-router'
import { PREVIEW_SCENARIOS, type PreviewScenario } from '@/features/devtools/games-preview/fixtures'
import {
  GamesPreview,
  type GamesPreviewSelection,
  PREVIEW_FRAMES,
  PREVIEW_LANGS,
  PREVIEW_THEMES,
  PREVIEW_VIEWS,
  type PreviewFrame,
  type PreviewLang,
  type PreviewTheme,
  type PreviewView,
} from '@/features/devtools/games-preview/GamesPreview'
import {
  LOOK_ROOMS,
  LOOK_TABLES,
  LOOK_TOGGLES,
  type LookRoom,
  type LookTable,
  type LookToggle,
} from '@/features/devtools/games-preview/TableLookSwatches'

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
    // Table look exploration (#623): room=plain|texture, table=game,
    // light=on, tilt=on.
    ...(LOOK_ROOMS.includes(search.room as LookRoom) ? { room: search.room as LookRoom } : {}),
    ...(LOOK_TABLES.includes(search.table as LookTable)
      ? { table: search.table as LookTable }
      : {}),
    ...(LOOK_TOGGLES.includes(search.light as LookToggle)
      ? { light: search.light as LookToggle }
      : {}),
    ...(LOOK_TOGGLES.includes(search.tilt as LookToggle)
      ? { tilt: search.tilt as LookToggle }
      : {}),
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
