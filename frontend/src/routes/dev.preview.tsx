import { createFileRoute, redirect } from '@tanstack/react-router'
import { PREVIEW_THEMES, type PreviewTheme } from '@/features/devtools/games-preview/GamesPreview'
import {
  PagePreview,
  type PagePreviewSelection,
  PREVIEW_PAGES,
  type PreviewPage,
} from '@/features/devtools/page-preview/PagePreview'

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
  }),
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
