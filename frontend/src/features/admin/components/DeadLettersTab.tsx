import { useCallback, useEffect, useState } from 'react'
import { admin, type DeadLetter, type DeadLetterService } from '@/features/admin/api'
import { ConfirmDialog } from '@/ui/confirm'
import { useToast } from '@/ui/Toast'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Admin.module.css'
import dl from './DeadLettersTab.module.css'

/** "3 min ago" style age of a failure; the exact time is in the title. */
function age(iso: string | undefined, now: number): string {
  if (!iso) return 'unknown'
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  if (s < 60) return `${s}s ago`
  if (s < 3600) return `${Math.floor(s / 60)} min ago`
  if (s < 86_400) return `${Math.floor(s / 3600)} h ago`
  return `${Math.floor(s / 86_400)} d ago`
}

const keyOf = (service: string, d: DeadLetter) => `${service}/${d.kind}/${d.source}/${d.id}`

/** A replay or discard waiting for the admin to confirm it. */
interface PendingAction {
  service: string
  letter: DeadLetter
  replay: boolean
}

function effectOf({ service, letter, replay }: PendingAction): string {
  if (!replay) return 'It is deleted without being processed.'
  return letter.kind === 'stream'
    ? `${service} runs its handler on this event again.`
    : 'The task goes back to its queue.'
}

/**
 * Dead letters of every service: Redis Streams entries a consumer group gave
 * up on and archived Asynq tasks. Replay hands one back to its service (the
 * group's handler runs again, or the task returns to its queue); discard
 * deletes it. The owning service does the work and user-service audits it.
 */
export function DeadLettersTab() {
  const toast = useToast()
  const [services, setServices] = useState<DeadLetterService[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState<string | null>(null)
  const [open, setOpen] = useState<Set<string>>(new Set())
  const [now, setNow] = useState(() => Date.now())
  const [pending, setPending] = useState<PendingAction | null>(null)

  const fetchAll = useCallback(() => {
    setLoading(true)
    admin
      .listDeadLetters()
      .then(r => {
        setServices(r.services)
        setNow(Date.now())
      })
      .catch(e => toast.showError(catchToAppError(e)))
      .finally(() => setLoading(false))
  }, [toast.showError])

  useEffect(() => {
    fetchAll()
  }, [fetchAll])

  async function act({ service, letter: d, replay }: PendingAction) {
    setPending(null)
    const key = keyOf(service, d)
    setBusy(key)
    try {
      const ref = { service, kind: d.kind, source: d.source, id: d.id }
      await (replay ? admin.replayDeadLetter(ref) : admin.discardDeadLetter(ref))
      toast.showInfo(replay ? 'Dead letter replayed.' : 'Dead letter discarded.')
    } catch (e) {
      toast.showError(catchToAppError(e))
    } finally {
      setBusy(null)
      fetchAll()
    }
  }

  function toggle(key: string) {
    setOpen(prev => {
      const next = new Set(prev)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })
  }

  const total = services.reduce((n, s) => n + s.dead_letters.length, 0)

  return (
    <div className={styles.panel} {...testId('deadletters-panel')}>
      <div className={styles.toolbar}>
        <p className={styles.muted} style={{ fontSize: 'var(--text-sm)' }} aria-live='polite'>
          {loading ? 'Loading...' : `${total} dead letter${total === 1 ? '' : 's'}`}
        </p>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={fetchAll}
          disabled={loading}
          {...testId('deadletters-refresh')}
        >
          Refresh
        </button>
      </div>

      {services.map(svc => (
        <section
          key={svc.service}
          className={dl.service}
          aria-labelledby={`dl-${svc.service}`}
          {...testId(`deadletters-service-${svc.service}`)}
        >
          <header className={dl.serviceHeader}>
            <h3 id={`dl-${svc.service}`} className={dl.serviceName}>
              {svc.service}
            </h3>
            {svc.available ? (
              <span className={dl.count}>{svc.dead_letters.length}</span>
            ) : (
              <span
                className={dl.unavailable}
                {...testId(`deadletters-unavailable-${svc.service}`)}
              >
                unavailable
              </span>
            )}
          </header>
          {svc.sources.length > 0 && (
            <ul className={dl.sources} aria-label={`${svc.service} sources`}>
              {svc.sources.map(src => (
                <li key={`${src.kind}/${src.name}`} className={dl.source}>
                  <span className={dl.kind} data-kind={src.kind}>
                    {src.kind}
                  </span>
                  {src.name}
                </li>
              ))}
            </ul>
          )}

          {svc.available && svc.dead_letters.length === 0 && (
            <p className={dl.none}>Nothing dead-lettered.</p>
          )}

          <ul className={dl.list}>
            {svc.dead_letters.map(d => {
              const key = keyOf(svc.service, d)
              const expanded = open.has(key)
              return (
                <li key={key} className={dl.item} {...testId(`deadletter-${d.id}`)}>
                  <div className={dl.itemHead}>
                    <span className={dl.kind} data-kind={d.kind}>
                      {d.kind}
                    </span>
                    <span className={dl.type}>{d.type}</span>
                    {/* A stream event's type is its stream: show the source once. */}
                    {d.source !== d.type && <span className={dl.sourceName}>{d.source}</span>}
                  </div>
                  <p className={dl.error}>{d.error || 'No error recorded'}</p>
                  <dl className={dl.meta}>
                    <div>
                      <dt>Attempts</dt>
                      <dd>{d.attempts > 0 ? d.attempts : 'unknown'}</dd>
                    </div>
                    <div>
                      <dt>Failed</dt>
                      <dd title={d.failed_at ? new Date(d.failed_at).toLocaleString() : undefined}>
                        {age(d.failed_at, now)}
                      </dd>
                    </div>
                    <div>
                      <dt>ID</dt>
                      <dd className={dl.id}>{d.id}</dd>
                    </div>
                  </dl>
                  <div className={dl.actions}>
                    <button
                      type='button'
                      className='btn btn-ghost btn-sm'
                      aria-expanded={expanded}
                      aria-controls={`payload-${key}`}
                      onClick={() => toggle(key)}
                      {...testId(`deadletter-payload-toggle-${d.id}`)}
                    >
                      {expanded ? 'Hide payload' : 'Payload'}
                    </button>
                    <button
                      type='button'
                      className='btn btn-secondary btn-sm'
                      disabled={busy !== null}
                      onClick={() => setPending({ service: svc.service, letter: d, replay: true })}
                      {...testId(`deadletter-replay-${d.id}`)}
                    >
                      Replay
                    </button>
                    <button
                      type='button'
                      className='btn btn-danger btn-sm'
                      disabled={busy !== null}
                      onClick={() => setPending({ service: svc.service, letter: d, replay: false })}
                      {...testId(`deadletter-discard-${d.id}`)}
                    >
                      Discard
                    </button>
                  </div>
                  {/* Always rendered so aria-controls never points at nothing. */}
                  <pre id={`payload-${key}`} className={dl.payload} hidden={!expanded}>
                    {d.payload}
                  </pre>
                </li>
              )
            })}
          </ul>
        </section>
      ))}

      {pending && (
        <ConfirmDialog
          title={pending.replay ? 'Replay this dead letter?' : 'Discard this dead letter?'}
          message={<p>{effectOf(pending)}</p>}
          confirmLabel={pending.replay ? 'Replay' : 'Discard'}
          danger={!pending.replay}
          onConfirm={() => act(pending)}
          onCancel={() => setPending(null)}
          testId='deadletter-confirm'
        />
      )}
    </div>
  )
}
