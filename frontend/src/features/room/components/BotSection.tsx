import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import type { BotProfile } from '@/lib/schema-generated.zod'
import { ErrorMessage } from '@/ui/ErrorMessage'
import { botDisplayName } from '@/utils/botNames'
import type { AppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

const KNOWN_PROFILES = new Set(['easy', 'medium', 'hard', 'aggressive'])

interface BotSectionProps {
  profiles: BotProfile[]
  selectedProfile: string
  onSelectProfile: (name: string) => void
  onAdd: () => void
  adding: boolean
  error: AppError | null
  /** Number the next bot will get, for the "Joins as Bot Hard #2" preview. */
  nextBotNumber?: number
}

export function BotSection({
  profiles,
  selectedProfile,
  onSelectProfile,
  onAdd,
  adding,
  error: botError,
  nextBotNumber = 1,
}: BotSectionProps) {
  const { t } = useTranslation()
  const selectId = useId()
  const selectRef = useRef<HTMLSelectElement>(null)
  // The panel opens from the toolbar or an empty seat; start on its control.
  useEffect(() => {
    selectRef.current?.focus()
  }, [])
  const hintId = useId()
  const profileName = (name: string) =>
    KNOWN_PROFILES.has(name)
      ? t(`bots.profile.${name}`)
      : name.charAt(0).toUpperCase() + name.slice(1)
  const known = KNOWN_PROFILES.has(selectedProfile)

  return (
    <section className={styles.popoverSection}>
      <h2 className={styles.popoverTitle}>{t('room.addBot')}</h2>
      <label className='label' htmlFor={selectId}>
        {t('room.botDifficulty')}
      </label>
      <div className={styles.botRow}>
        <select
          id={selectId}
          ref={selectRef}
          {...testId('add-bot-select')}
          className={`input ${styles.select}`}
          value={selectedProfile}
          disabled={adding}
          aria-describedby={hintId}
          onChange={e => onSelectProfile(e.target.value)}
        >
          {profiles.map(p => (
            <option key={p.name} value={p.name}>
              {profileName(p.name)}
            </option>
          ))}
        </select>
        <button
          type='button'
          {...testId('add-bot-btn')}
          className='btn btn-primary'
          disabled={adding}
          onClick={onAdd}
        >
          {adding ? t('room.addingBot') : t('room.addBot')}
        </button>
      </div>
      <div id={hintId} className={styles.botHint} {...testId('add-bot-hint')}>
        {known && <p>{t(`room.botProfileHint.${selectedProfile}`)}</p>}
        <p className={styles.botPreview}>
          {t('room.botJoinsAs', {
            name: botDisplayName(t, selectedProfile, nextBotNumber),
          })}
        </p>
      </div>
      <ErrorMessage error={botError} />
    </section>
  )
}
