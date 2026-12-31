import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { useFlag, useFlagsStatus } from '@unleash/proxy-client-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Flags } from '@/lib/flags'
import type { Gif } from '@/lib/schema-generated.zod'
import { Popover, usePopover } from '@/ui/popover'
import { testId } from '@/utils/testId'
import { gifConfigKey, gifSearchFailure, gifs } from './api'
import { GifImage } from './GifImage'
import styles from './GifPicker.module.css'

/** Wait for a pause in typing: every uncached search spends app-wide budget. */
const SEARCH_DEBOUNCE_MS = 500

interface Props {
  /** Receives the chosen GIF; the caller sends it as a message. */
  onSelect: (gif: Gif) => void
  /** Test id of the trigger; the panel and its parts derive theirs from it. */
  testId: string
  disabled?: boolean
}

/**
 * True when the GIF button should show: the server has a GIPHY key and the
 * `chat-gifs-enabled` flag is on. While flags load, the server's answer
 * decides, so the button does not flash.
 */
export function useGifsEnabled(): boolean {
  const { flagsReady } = useFlagsStatus()
  const flag = useFlag(Flags.ChatGifsEnabled)
  const { data } = useQuery({
    queryKey: gifConfigKey,
    queryFn: gifs.config,
    staleTime: 5 * 60_000,
    retry: false,
  })
  return data?.enabled === true && (!flagsReady || flag)
}

/**
 * GIF button for a message input, next to the emoji button. Opens a GIPHY
 * search (trending until the player types) in a popover above the input
 * and hands the chosen GIF to `onSelect`, closing the picker. Renders
 * nothing when GIFs are off.
 */
export function GifPickerButton({ onSelect, testId: tid, disabled }: Props) {
  const { t } = useTranslation()
  const enabled = useGifsEnabled()
  const pop = usePopover()
  if (!enabled) return null
  return (
    <>
      <button
        type='button'
        className={styles.trigger}
        {...pop.triggerProps}
        aria-label={t('gif.open')}
        title={t('gif.open')}
        disabled={disabled}
        {...testId(tid)}
      >
        {t('gif.button')}
      </button>
      <Popover
        {...pop.popoverProps}
        placement='top-end'
        aria-label={t('gif.picker')}
        className={styles.panel}
        testId={`${tid}-panel`}
      >
        <GifSearchPanel
          tid={tid}
          onSelect={gif => {
            pop.close()
            onSelect(gif)
          }}
        />
      </Popover>
    </>
  )
}

function useDebounced<T>(value: T, ms: number): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), ms)
    return () => clearTimeout(id)
  }, [value, ms])
  return debounced
}

function GifSearchPanel({ tid, onSelect }: { tid: string; onSelect: (gif: Gif) => void }) {
  const { t, i18n } = useTranslation()
  const qc = useQueryClient()
  const lang = i18n.language?.startsWith('es') ? 'es' : 'en'
  const [input, setInput] = useState('')
  const query = useDebounced(input.trim(), SEARCH_DEBOUNCE_MS)
  const [playing, setPlaying] = useState<string | null>(null)

  const search = useInfiniteQuery({
    queryKey: ['gifs', 'search', lang, query.toLowerCase()],
    queryFn: ({ pageParam }) => gifs.search(query, pageParam, lang),
    initialPageParam: 0,
    getNextPageParam: last => last.next_offset,
    staleTime: 5 * 60_000,
    // A retry spends another call of the app-wide budget.
    retry: false,
  })

  const failure = search.error ? gifSearchFailure(search.error) : null
  useEffect(() => {
    // The server turned GIFs off since the button loaded: hide it.
    if (failure === 'off') qc.invalidateQueries({ queryKey: gifConfigKey })
  }, [failure, qc])

  // GIPHY pages can repeat a GIF; the grid keys by id.
  const unique = [
    ...new Map((search.data?.pages.flatMap(p => p.items) ?? []).map(g => [g.id, g])).values(),
  ]

  let status: string | null = null
  if (failure === 'busy') status = t('gif.busy')
  else if (failure === 'off') status = t('gif.off')
  else if (failure === 'error') status = t('gif.error')
  else if (search.isPending) status = t('gif.loading')
  else if (unique.length === 0) status = t('gif.empty')

  return (
    <div className={styles.root}>
      <input
        type='search'
        className={`input ${styles.search}`}
        placeholder={t('gif.search')}
        aria-label={t('gif.search')}
        value={input}
        onChange={e => setInput(e.target.value)}
        maxLength={50}
        {...testId(`${tid}-search`)}
      />
      <div className={styles.viewport} aria-busy={search.isFetching}>
        {unique.length > 0 && (
          <ul
            className={styles.grid}
            aria-label={query ? t('gif.results') : t('gif.trending')}
            {...testId(`${tid}-results`)}
          >
            {unique.map(gif => (
              <li key={gif.id} className={styles.cell}>
                <button
                  type='button'
                  className={styles.result}
                  aria-label={gif.title || t('gif.untitled')}
                  onClick={() => onSelect(gif)}
                  onPointerEnter={() => setPlaying(gif.id)}
                  onPointerLeave={() => setPlaying(p => (p === gif.id ? null : p))}
                  onFocus={() => setPlaying(gif.id)}
                  onBlur={() => setPlaying(p => (p === gif.id ? null : p))}
                  {...testId(`${tid}-result-${gif.id}`)}
                >
                  <GifImage gif={gif} playing={playing === gif.id} />
                </button>
              </li>
            ))}
          </ul>
        )}
        {status && (
          <p className={styles.status} role='status' {...testId(`${tid}-status`)}>
            {status}
          </p>
        )}
        {search.hasNextPage && !failure && (
          <button
            type='button'
            className={`btn btn-ghost btn-sm ${styles.more}`}
            onClick={() => search.fetchNextPage()}
            disabled={search.isFetchingNextPage}
            {...testId(`${tid}-more`)}
          >
            {search.isFetchingNextPage ? t('gif.loading') : t('gif.more')}
          </button>
        )}
      </div>
      <p className={styles.attribution} {...testId(`${tid}-attribution`)}>
        {t('gif.poweredBy')}
      </p>
    </div>
  )
}
