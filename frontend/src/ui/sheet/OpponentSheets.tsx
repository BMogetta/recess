import { type ReactNode, useState } from 'react'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import styles from './Sheet.module.css'

export interface OpponentSheet {
  id: string
  name: string
  ready?: boolean
  /** Secret sheets render as a placeholder and cannot be opened. */
  hidden?: boolean
  /** Renders the opponent's sheet read-only; used for the thumbnail and the full view. */
  render?: () => ReactNode
}

/** Compact read-only thumbnails of the other players' sheets, expandable. */
export function OpponentSheets({ opponents }: { opponents: OpponentSheet[] }) {
  const [openId, setOpenId] = useState<string | null>(null)
  const open = opponents.find(o => o.id === openId && !o.hidden && o.render)
  return (
    <section className={styles.opponents} aria-label='Other players' {...testId('opponent-sheets')}>
      {opponents.map(o =>
        o.hidden || !o.render ? (
          <div key={o.id} className={styles.thumb} data-hidden='true'>
            <span className={styles.thumbSecret} aria-hidden='true'>
              ?
            </span>
            <span className={styles.thumbName}>
              {o.name}
              <span className={styles.srOnly}>, sheet is secret</span>
            </span>
          </div>
        ) : (
          <button
            key={o.id}
            type='button'
            className={styles.thumb}
            onClick={() => setOpenId(o.id)}
            aria-label={`View ${o.name}'s sheet`}
            {...testId(`opponent-thumb-${o.id}`)}
          >
            <span className={styles.thumbPreview} aria-hidden='true' inert={true}>
              <span className={styles.thumbScale}>{o.render()}</span>
            </span>
            <span className={styles.thumbName} aria-hidden='true'>
              {o.ready && <span className={styles.readyDot}>✓</span>} {o.name}
            </span>
          </button>
        ),
      )}
      {open?.render && (
        <ModalOverlay onClose={() => setOpenId(null)}>
          <div
            className={styles.opponentDialog}
            role='dialog'
            aria-modal='true'
            aria-labelledby='opponent-sheet-title'
            {...testId('opponent-sheet-dialog')}
          >
            <header className={styles.opponentHeader}>
              <h2 id='opponent-sheet-title'>{open.name}&apos;s sheet</h2>
              <button
                type='button'
                className='btn btn-ghost btn-sm'
                onClick={() => setOpenId(null)}
              >
                Close
              </button>
            </header>
            <div className={styles.opponentBody}>{open.render()}</div>
          </div>
        </ModalOverlay>
      )}
    </section>
  )
}
