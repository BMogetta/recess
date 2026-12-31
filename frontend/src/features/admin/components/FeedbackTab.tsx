import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { FEEDBACK_PAGE_SIZE, feedback } from '@/features/feedback/api'
import type { Feedback, FeedbackStatus } from '@/lib/schema-generated.zod'
import { feedbackStatusSchema } from '@/lib/schema-generated.zod'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Admin.module.css'
import own from './FeedbackTab.module.css'

type Filter = FeedbackStatus | 'all'
const FILTERS: Filter[] = [...feedbackStatusSchema.options, 'all']

const CATEGORY_LABELS: Record<Feedback['category'], string> = {
  bug: 'Bug',
  suggestion: 'Suggestion',
  other: 'Other',
}

/** Admin triage of in-app feedback: filter by status, read, mark seen or closed. */
export function FeedbackTab() {
  const toast = useToast()
  const queryClient = useQueryClient()
  const [filter, setFilter] = useState<Filter>('new')
  // The open entry is a snapshot, so it stays open after a status change
  // filters it out of the list.
  const [selected, setSelected] = useState<Feedback | null>(null)
  const [pending, setPending] = useState(false)
  const headingRef = useRef<HTMLHeadingElement>(null)
  // The row to give focus back to when the detail closes.
  const returnTo = useRef<string | null>(null)

  const { data, isPending, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
    queryKey: ['admin', 'feedback', filter],
    queryFn: ({ pageParam }) =>
      feedback.list(filter === 'all' ? undefined : filter, pageParam, FEEDBACK_PAGE_SIZE),
    initialPageParam: 0,
    getNextPageParam: (last, pages) =>
      last.length < FEEDBACK_PAGE_SIZE ? undefined : pages.length * FEEDBACK_PAGE_SIZE,
  })
  const items = data?.pages.flat() ?? []

  // Opening an entry replaces the table, so focus moves to its heading;
  // closing it puts focus back on the row it came from.
  const selectedId = selected?.id
  useEffect(() => {
    if (selectedId) {
      headingRef.current?.focus()
      return
    }
    if (returnTo.current) {
      document.getElementById(rowId(returnTo.current))?.focus()
      returnTo.current = null
    }
  }, [selectedId])

  function open(item: Feedback) {
    returnTo.current = item.id
    setSelected(item)
  }

  async function setStatus(item: Feedback, status: FeedbackStatus) {
    setPending(true)
    try {
      await feedback.setStatus(item.id, status)
      setSelected({ ...item, status })
      // The clicked button goes away with the old status.
      headingRef.current?.focus()
      await queryClient.invalidateQueries({ queryKey: ['admin', 'feedback'] })
    } catch (e) {
      toast.showError(catchToAppError(e))
    } finally {
      setPending(false)
    }
  }

  return (
    <div className={styles.panel} {...testId('feedback-panel')}>
      <div className={styles.toolbar}>
        <div className={styles.filterGroup}>
          {FILTERS.map(s => (
            <button
              type='button'
              key={s}
              className={`btn btn-sm ${filter === s ? 'btn-primary' : 'btn-ghost'}`}
              aria-pressed={filter === s}
              onClick={() => {
                setFilter(s)
                returnTo.current = null
                setSelected(null)
              }}
              {...testId(`feedback-filter-${s}`)}
            >
              {s}
            </button>
          ))}
        </div>
      </div>

      {selected ? (
        <div className={`card ${styles.detailCard}`} {...testId('feedback-detail')}>
          <div className={styles.detailHeader}>
            <h3 ref={headingRef} tabIndex={-1} className={own.heading}>
              Feedback
            </h3>
            <button
              type='button'
              className='btn btn-ghost btn-sm'
              onClick={() => setSelected(null)}
            >
              Back
            </button>
          </div>
          <dl className={styles.detailList}>
            <dt>Status</dt>
            <dd aria-live='polite'>
              <span
                className={styles.statusBadge}
                data-status={selected.status}
                {...testId('feedback-status')}
              >
                {selected.status}
              </span>
            </dd>
            <dt>Category</dt>
            <dd>{CATEGORY_LABELS[selected.category]}</dd>
            <dt>Player</dt>
            <dd className={own.wrap}>{selected.player_id}</dd>
            <dt>Page</dt>
            <dd className={own.wrap}>{selected.route}</dd>
            <dt>Version</dt>
            <dd className={own.wrap}>{selected.app_version}</dd>
            <dt>Date</dt>
            <dd>{new Date(selected.created_at).toLocaleString()}</dd>
          </dl>
          <p className={own.description} {...testId('feedback-description-text')}>
            {selected.description}
          </p>
          {selected.has_screenshot && (
            <a
              href={feedback.screenshotUrl(selected.id)}
              target='_blank'
              rel='noopener noreferrer'
              className={own.shotLink}
              {...testId('feedback-screenshot-link')}
            >
              <img
                src={feedback.screenshotUrl(selected.id)}
                alt='Screenshot attached by the player (opens full size)'
                className={own.shot}
                loading='lazy'
              />
            </a>
          )}
          <div className={styles.actionRow}>
            {feedbackStatusSchema.options
              .filter(s => s !== selected.status)
              .map(s => (
                <button
                  type='button'
                  key={s}
                  className={`btn btn-sm ${s === 'closed' ? 'btn-secondary' : 'btn-ghost'}`}
                  disabled={pending}
                  onClick={() => setStatus(selected, s)}
                  {...testId(`feedback-mark-${s}`)}
                >
                  Mark {s}
                </button>
              ))}
          </div>
        </div>
      ) : isPending ? (
        <p className={styles.empty}>Loading...</p>
      ) : items.length === 0 ? (
        <p className={styles.empty} {...testId('feedback-empty')}>
          No feedback found.
        </p>
      ) : (
        <>
          <div className={own.tableScroll}>
            <table className={styles.table} {...testId('feedback-table')}>
              <thead>
                <tr>
                  <th>Status</th>
                  <th>Category</th>
                  <th>Description</th>
                  <th>Page</th>
                  <th>Date</th>
                </tr>
              </thead>
              <tbody>
                {items.map(f => (
                  <tr key={f.id} {...testId(`feedback-row-${f.id}`)}>
                    <td>
                      <span className={styles.statusBadge} data-status={f.status}>
                        {f.status}
                      </span>
                    </td>
                    <td>
                      {CATEGORY_LABELS[f.category]}
                      {f.has_screenshot && <span className={own.shotTag}> + screenshot</span>}
                    </td>
                    <td className={own.summary}>
                      <button
                        type='button'
                        id={rowId(f.id)}
                        className={own.openBtn}
                        onClick={() => open(f)}
                        {...testId(`feedback-open-${f.id}`)}
                      >
                        {f.description}
                      </button>
                    </td>
                    <td className={styles.muted}>{f.route}</td>
                    <td className={styles.muted}>{new Date(f.created_at).toLocaleDateString()}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {hasNextPage && (
            <button
              type='button'
              className={`btn btn-ghost btn-sm ${own.more}`}
              disabled={isFetchingNextPage}
              onClick={() => fetchNextPage()}
              {...testId('feedback-load-more')}
            >
              {isFetchingNextPage ? 'Loading...' : 'Load more'}
            </button>
          )}
        </>
      )}
    </div>
  )
}

function rowId(id: string): string {
  return `feedback-open-${id}`
}
