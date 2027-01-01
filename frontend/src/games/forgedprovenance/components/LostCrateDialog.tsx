import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { testId } from '@/utils/testId'
import { Crate } from './Crate'
import styles from './LostCrateDialog.module.css'
import { TILES, type Tile } from './types'

interface Props {
  held: Record<Tile, number>
  pending: boolean
  onLose: (tile: Tile) => void
  /** Hides the dialog; the status bar can reopen it. The choice stays owed. */
  onClose: () => void
}

/**
 * The appraiser's secret choice after their own Cursed Forgery stopped the
 * appraisal: which crate to lose for good. Only they see this, and nobody
 * else learns the answer.
 * @package
 */
export function LostCrateDialog({ held, pending, onLose, onClose }: Props) {
  const { t } = useTranslation()
  const titleId = useId()
  const textId = useId()
  return (
    <ModalOverlay onClose={onClose}>
      <div
        className={styles.dialog}
        role='dialog'
        aria-modal='true'
        aria-labelledby={titleId}
        aria-describedby={textId}
        {...testId('fp-discard-dialog')}
      >
        <h2 id={titleId} className={styles.title}>
          {t('forgedprovenance.discard.title')}
        </h2>
        <p id={textId} className={styles.text}>
          {t('forgedprovenance.discard.text')}
        </p>
        <div className={styles.choices}>
          {TILES.filter(tile => held[tile] > 0).map(tile => (
            <button
              key={tile}
              type='button'
              className={styles.choice}
              disabled={pending}
              onClick={() => onLose(tile)}
              {...testId(`fp-lose-${tile}`)}
            >
              <span className={styles.crate}>
                <Crate state={tile} />
              </span>
              {t(`forgedprovenance.discard.${tile}`, { count: held[tile] })}
            </button>
          ))}
        </div>
        <button
          type='button'
          className='btn btn-ghost btn-sm'
          onClick={onClose}
          {...testId('fp-discard-later')}
        >
          {t('forgedprovenance.discard.later')}
        </button>
      </div>
    </ModalOverlay>
  )
}
