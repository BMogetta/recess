import { useCallback, useEffect, useState } from 'react'
import { type AuditLog, type AuditLogFilter, admin } from '@/features/admin/api'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Admin.module.css'

const PAGE_SIZE = 50

// Services that write to the audit trail (admin.audit_logs.service).
const SERVICES = ['user-service', 'game-server', 'chat-service'] as const
const ACTIONS = [
  'ban_issued',
  'ban_lifted',
  'report_reviewed',
  'email_added',
  'email_removed',
  'role_changed',
  'broadcast_sent',
  'session_force_closed',
  'message_hidden',
  'dm_read',
] as const
// Must match the target_type values written to admin.audit_logs.
const TARGET_TYPES = [
  'player',
  'allowed_email',
  'report',
  'ban',
  'broadcast',
  'session',
  'room_message',
  'dm_conversation',
] as const

const label = (s: string) => s.split('_').join(' ')

export function AuditLogTab() {
  const toast = useToast()
  const [logs, setLogs] = useState<AuditLog[]>([])
  const [loading, setLoading] = useState(true)
  const [service, setService] = useState('')
  const [action, setAction] = useState('')
  const [targetType, setTargetType] = useState('')
  const [page, setPage] = useState(0)

  const fetchLogs = useCallback(() => {
    setLoading(true)
    const filter: AuditLogFilter = { limit: PAGE_SIZE, offset: page * PAGE_SIZE }
    if (service) filter.service = service
    if (action) filter.action = action
    if (targetType) filter.target_type = targetType

    admin
      .listAuditLogs(filter)
      .then(setLogs)
      .catch(e => toast.showError(catchToAppError(e)))
      .finally(() => setLoading(false))
  }, [service, action, targetType, page, toast.showError])

  useEffect(() => {
    fetchLogs()
  }, [fetchLogs])

  function handleFilterChange(next: { service?: string; action?: string; targetType?: string }) {
    if (next.service !== undefined) setService(next.service)
    if (next.action !== undefined) setAction(next.action)
    if (next.targetType !== undefined) setTargetType(next.targetType)
    setPage(0)
  }

  return (
    <div className={styles.panel} {...testId('audit-panel')}>
      <div className={styles.toolbar}>
        <div className={styles.filterGroup}>
          <select
            className='input input-sm'
            aria-label='Filter by service'
            value={service}
            onChange={e => handleFilterChange({ service: e.target.value })}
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
            aria-label='Filter by action'
            value={action}
            onChange={e => handleFilterChange({ action: e.target.value })}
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
            aria-label='Filter by target type'
            value={targetType}
            onChange={e => handleFilterChange({ targetType: e.target.value })}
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

      {loading ? (
        <p className={styles.empty}>Loading...</p>
      ) : logs.length === 0 ? (
        <p className={styles.empty} {...testId('audit-empty')}>
          No audit logs found.
        </p>
      ) : (
        <table className={styles.table} {...testId('audit-table')}>
          <thead>
            <tr>
              <th>Time</th>
              <th>Service</th>
              <th>Action</th>
              <th>Target</th>
              <th>Target ID</th>
              <th>Actor</th>
            </tr>
          </thead>
          <tbody>
            {logs.map(log => (
              <tr key={log.id} {...testId(`audit-row-${log.id}`)}>
                <td className={styles.muted}>{new Date(log.created_at).toLocaleString()}</td>
                <td>{log.service}</td>
                <td>
                  <span className={styles.statusBadge} data-status={log.action}>
                    {label(log.action)}
                  </span>
                </td>
                <td>{log.target_type}</td>
                <td
                  className={styles.muted}
                  style={{ fontFamily: 'monospace', fontSize: 'var(--text-xs)' }}
                >
                  {log.target_id.slice(0, 8)}
                </td>
                <td
                  className={styles.muted}
                  style={{ fontFamily: 'monospace', fontSize: 'var(--text-xs)' }}
                >
                  {log.actor_id.slice(0, 8)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
