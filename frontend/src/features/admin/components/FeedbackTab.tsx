import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { feedback } from '@/features/feedback/api'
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

  const { data, isPending } = useQuery({
    queryKey: ['admin', 'feedback', filter],
    queryFn: () => feedback.list(filter === 'all' ? undefined : filter),
  })
  const items = data ?? []

  async function setStatus(item: Feedback, status: FeedbackStatus) {
    try {
      await feedback.setStatus(item.id, status)
      setSelected({ ...item, status })
      await queryClient.invalidateQueries({ queryKey: ['admin', 'feedback'] })
    } catch (e) {
      toast.showError(catchToAppError(e))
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
            <h3>Feedback</h3>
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
            <dd>
              <span className={styles.statusBadge} data-status={selected.status}>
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
                alt='Screenshot attached by the player'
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
                <tr
                  key={f.id}
                  className={styles.clickableRow}
                  tabIndex={0}
                  onClick={() => setSelected(f)}
                  onKeyDown={e => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault()
                      setSelected(f)
                    }
                  }}
                  {...testId(`feedback-row-${f.id}`)}
                >
                  <td>
                    <span className={styles.statusBadge} data-status={f.status}>
                      {f.status}
                    </span>
                  </td>
                  <td>
                    {CATEGORY_LABELS[f.category]}
                    {f.has_screenshot && <span className={own.shotTag}> + screenshot</span>}
                  </td>
                  <td className={own.summary}>{f.description}</td>
                  <td className={styles.muted}>{f.route}</td>
                  <td className={styles.muted}>{new Date(f.created_at).toLocaleDateString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
