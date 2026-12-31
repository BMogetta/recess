import { useCallback, useEffect, useRef, useState } from 'react'
import { type AuditLog, type AuditLogFilter, admin } from '@/features/admin/api'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Admin.module.css'

const PAGE_SIZE = 50
// Typing in the actor or target field queries once the admin pauses.
const TEXT_FILTER_DELAY_MS = 300
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

// Services that write to the audit trail (admin.audit_logs.service).
const SERVICES = ['user-service', 'game-server', 'chat-service'] as const
// Must match the actions in shared/audit.
const ACTIONS = [
  'ban_issued',
  'ban_lifted',
  'report_reviewed',
  'email_added',
  'email_removed',
  'role_changed',
  'broadcast_sent',
  'feedback_status_changed',
  'session_force_closed',
  'message_hidden',
  'dm_read',
  'dead_letter_replayed',
  'dead_letter_discarded',
] as const
// Must match the target_type values written to admin.audit_logs.
const TARGET_TYPES = [
  'player',
  'allowed_email',
  'report',
  'ban',
  'broadcast',
  'feedback',
  'session',
  'room_message',
  'dm_conversation',
  'dead_letter',
] as const

const label = (s: string) => s.split('_').join(' ')

// Force-close rows from before the reason column keep it in details.
function reasonOf(log: AuditLog): string {
  if (log.reason) return log.reason
  const legacy = log.details?.reason
  return typeof legacy === 'string' && legacy !== '' ? legacy : '-'
}

/** Returns value once it has not changed for delayMs. */
function useSettled(value: string, delayMs: number): string {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setSettled(value), delayMs)
    return () => clearTimeout(id)
  }, [value, delayMs])
  return settled
}

export function AuditLogTab() {
  const toast = useToast()
  const [logs, setLogs] = useState<AuditLog[]>([])
  const [loading, setLoading] = useState(true)
  const [service, setService] = useState('')
  const [action, setAction] = useState('')
  const [targetType, setTargetType] = useState('')
  const [actorInput, setActorInput] = useState('')
  const [targetInput, setTargetInput] = useState('')
  const [page, setPage] = useState(0)

  const actor = useSettled(actorInput.trim(), TEXT_FILTER_DELAY_MS)
  const target = useSettled(targetInput.trim(), TEXT_FILTER_DELAY_MS)
  const actorInvalid = actor !== '' && !UUID_RE.test(actor)

  // Any filter change goes back to the first page, in the same render so the
  // query never runs with the old page.
  const filterKey = [actor, target, service, action, targetType].join('|')
  const [lastFilterKey, setLastFilterKey] = useState(filterKey)
  if (filterKey !== lastFilterKey) {
    setLastFilterKey(filterKey)
    setPage(0)
  }

  // Only the latest query may fill the table: debounced typing can leave an
  // older, slower response in flight.
  const latestQuery = useRef(0)

  const fetchLogs = useCallback(() => {
    const query = ++latestQuery.current
    // The server answers 400 for an actor that is not a player ID; show no
    // rows rather than the previous filter's.
    if (actorInvalid) {
      setLogs([])
      setLoading(false)
      return
    }
    setLoading(true)
    const filter: AuditLogFilter = { limit: PAGE_SIZE, offset: page * PAGE_SIZE }
    if (actor) filter.actor = actor
    if (target) filter.target = target
    if (service) filter.service = service
    if (action) filter.action = action
    if (targetType) filter.target_type = targetType

    admin
      .listAuditLogs(filter)
      .then(rows => {
        if (query === latestQuery.current) setLogs(rows)
      })
      .catch(e => {
        if (query === latestQuery.current) toast.showError(catchToAppError(e))
      })
      .finally(() => {
        if (query === latestQuery.current) setLoading(false)
      })
  }, [actor, actorInvalid, target, service, action, targetType, page, toast.showError])

  useEffect(() => {
    fetchLogs()
  }, [fetchLogs])

  return (
    <div className={styles.panel} {...testId('audit-panel')}>
      <div className={styles.toolbar}>
        <div className={`${styles.filterGroup} ${styles.auditFilters}`}>
          <input
            className='input input-sm'
            aria-label='Filter by actor ID'
            aria-invalid={actorInvalid || undefined}
            aria-describedby={actorInvalid ? 'audit-actor-error' : undefined}
            placeholder='Actor ID'
            value={actorInput}
            onChange={e => setActorInput(e.target.value)}
            {...testId('audit-filter-actor')}
          />
          <input
            className='input input-sm'
            aria-label='Filter by target ID'
            placeholder='Target ID'
            maxLength={320}
            value={targetInput}
            onChange={e => setTargetInput(e.target.value)}
            {...testId('audit-filter-target-id')}
          />
          <select
            className='input input-sm'
            aria-label='Filter by action'
            value={action}
            onChange={e => setAction(e.target.value)}
            {...testId('audit-filter-action')}
          >
            <option value=''>All actions</option>
            {ACTIONS.map(a => (
              <option key={a} value={a}>
                {label(a)}
              </option>
            ))}
          </select>
          <select
            className='input input-sm'
            aria-label='Filter by service'
            value={service}
            onChange={e => setService(e.target.value)}
            {...testId('audit-filter-service')}
          >
            <option value=''>All services</option>
            {SERVICES.map(s => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
          <select
            className='input input-sm'
            aria-label='Filter by target type'
            value={targetType}
            onChange={e => setTargetType(e.target.value)}
            {...testId('audit-filter-target')}
          >
            <option value=''>All targets</option>
            {TARGET_TYPES.map(t => (
              <option key={t} value={t}>
                {label(t)}
              </option>
            ))}
          </select>
        </div>
        <div className={styles.filterGroup}>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            disabled={page === 0}
            onClick={() => setPage(p => p - 1)}
            {...testId('audit-prev')}
          >
            Prev
          </button>
          <span
            className={styles.muted}
            style={{ fontSize: 'var(--text-xs)', alignSelf: 'center' }}
          >
            Page {page + 1}
          </span>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            disabled={logs.length < PAGE_SIZE}
            onClick={() => setPage(p => p + 1)}
            {...testId('audit-next')}
          >
            Next
          </button>
        </div>
      </div>

      {actorInvalid && (
        <p id='audit-actor-error' className={styles.fieldError} role='alert'>
          Actor ID must be a player ID (UUID).
        </p>
      )}

      {loading ? (
        <p className={styles.empty}>Loading...</p>
      ) : actorInvalid || logs.length === 0 ? (
        <p className={styles.empty} {...testId('audit-empty')}>
          No audit logs found.
        </p>
      ) : (
        // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrollable region must be reachable by keyboard
        <section className={styles.tableScroll} tabIndex={0} aria-label='Audit log entries'>
          <table className={styles.table} {...testId('audit-table')}>
            <thead>
              <tr>
                <th>Time</th>
                <th>Action</th>
                <th>Actor</th>
                <th>Target</th>
                <th>Reason</th>
                <th>Service</th>
              </tr>
            </thead>
            <tbody>
              {logs.map(log => (
                <tr key={log.id} {...testId(`audit-row-${log.id}`)}>
                  <td className={styles.muted}>{new Date(log.created_at).toLocaleString()}</td>
                  <td>
                    <span className={styles.statusBadge} data-status={log.action}>
                      {label(log.action)}
                    </span>
                  </td>
                  <td>
                    <button
                      type='button'
                      className={styles.idButton}
                      title={`Show actions by ${log.actor_id}`}
                      aria-label={`Filter by actor ${log.actor_id}`}
                      onClick={() => setActorInput(log.actor_id)}
                      {...testId(`audit-actor-${log.id}`)}
                    >
                      {log.actor_id.slice(0, 8)}
                    </button>
                  </td>
                  <td>
                    <span className={styles.muted}>{label(log.target_type)} </span>
                    <button
                      type='button'
                      className={styles.idButton}
                      title={`Show actions on ${log.target_id}`}
                      aria-label={`Filter by target ${log.target_id}`}
                      onClick={() => setTargetInput(log.target_id)}
                      {...testId(`audit-target-${log.id}`)}
                    >
                      {log.target_id.slice(0, 8)}
                    </button>
                  </td>
                  <td className={styles.reasonCell}>{reasonOf(log)}</td>
                  <td className={styles.muted}>{log.service}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </div>
  )
}
