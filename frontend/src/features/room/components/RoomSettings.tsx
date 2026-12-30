import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { rooms } from '@/features/room/api'
import type { LobbySetting } from '@/lib/schema-generated.zod'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from './RoomSettings.module.css'

interface Props {
  roomId: string
  isOwner: boolean
  /** Descriptor list from GET /games — defines types, labels, options. */
  descriptors: LobbySetting[]
  /** Current values from RoomView.settings. */
  values: Record<string, string>
  /** Called after a setting is successfully saved so Room.tsx can update its state. */
  onSettingChange: (key: string, value: string) => void
}

export function RoomSettings({ roomId, isOwner, descriptors, values, onSettingChange }: Props) {
  const { t } = useTranslation()
  const [pending, setPending] = useState<string | null>(null)
  const [errors, setErrors] = useState<Record<string, string>>({})

  async function handleChange(key: string, value: string) {
    setPending(key)
    setErrors(e => ({ ...e, [key]: '' }))
    try {
      await rooms.updateSetting(roomId, key, value)
      onSettingChange(key, value)
    } catch (err) {
      setErrors(e => ({
        ...e,
        [key]: catchToAppError(err).message,
      }))
    } finally {
      setPending(null)
    }
  }

  if (descriptors.length === 0) return null

  return (
    <section className={styles.root} {...testId('lobby-settings')}>
      <h2 className={styles.title}>{t('room.gameSettings')}</h2>
      {!isOwner && (
        <p className={styles.hostOnly} {...testId('settings-host-only')}>
          {t('room.settingsHostOnly')}
        </p>
      )}
      <div className={styles.list}>
        {descriptors.map(setting => (
          <SettingRow
            key={setting.key}
            setting={setting}
            value={values[setting.key] ?? setting.default}
            isOwner={isOwner}
            isPending={pending === setting.key}
            error={errors[setting.key]}
            onChange={value => handleChange(setting.key, value)}
          />
        ))}
      </div>
    </section>
  )
}

// --- SettingRow --------------------------------------------------------------

interface RowProps {
  setting: LobbySetting
  value: string
  isOwner: boolean
  isPending: boolean
  error?: string
  onChange: (value: string) => void
}

function SettingRow({ setting, value, isOwner, isPending, error, onChange }: RowProps) {
  const { t } = useTranslation()
  const controlId = useId()
  const descId = useId()
  const errorId = useId()
  const describedBy =
    [setting.description ? descId : '', error ? errorId : ''].filter(Boolean).join(' ') || undefined
  return (
    <div
      className={styles.row}
      data-pending={isPending || undefined}
      {...testId(`setting-row-${setting.key}`)}
    >
      <div className={styles.labelGroup}>
        {isOwner ? (
          <label className={styles.settingLabel} htmlFor={controlId}>
            {setting.label}
          </label>
        ) : (
          <span className={styles.settingLabel}>{setting.label}</span>
        )}
        {setting.description && (
          <span id={descId} className={styles.settingDesc}>
            {setting.description}
          </span>
        )}
      </div>

      <div className={styles.control}>
        {isOwner ? (
          <SettingControl
            id={controlId}
            describedBy={describedBy}
            setting={setting}
            value={value}
            isPending={isPending}
            onChange={onChange}
          />
        ) : (
          <ReadonlyValue setting={setting} value={value} />
        )}
        {/* Always mounted so screen readers announce the text change. */}
        <span className={styles.pending} role='status'>
          {isPending ? t('room.saving') : ''}
        </span>
        {error && (
          <span id={errorId} className={styles.error} role='alert'>
            {error}
          </span>
        )}
      </div>
    </div>
  )
}

// --- SettingControl (owner only) ---------------------------------------------

interface ControlProps {
  id: string
  describedBy?: string
  setting: LobbySetting
  value: string
  isPending: boolean
  onChange: (value: string) => void
}

function SettingControl({ id, describedBy, setting, value, isPending, onChange }: ControlProps) {
  if (setting.type === 'select' && setting.options) {
    return (
      <select
        id={id}
        aria-describedby={describedBy}
        className={`input ${styles.select}`}
        value={value}
        disabled={isPending}
        {...testId(`setting-select-${setting.key}`)}
        onChange={e => onChange(e.target.value)}
      >
        {setting.options.map(opt => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
    )
  }

  if (setting.type === 'int') {
    return (
      <input
        id={id}
        aria-describedby={describedBy}
        type='number'
        className={`input ${styles.number}`}
        value={value}
        disabled={isPending}
        min={setting.min}
        max={setting.max}
        {...testId(`setting-input-${setting.key}`)}
        onChange={e => onChange(e.target.value)}
        onBlur={e => onChange(e.target.value)}
      />
    )
  }

  return null
}

// --- ReadonlyValue (non-owners) ----------------------------------------------

function ReadonlyValue({ setting, value }: { setting: LobbySetting; value: string }) {
  // For select settings, show the human-readable label instead of the raw value.
  if (setting.type === 'select' && setting.options) {
    const opt = setting.options.find(o => o.value === value)
    return (
      <span className={styles.readonlyValue} {...testId(`setting-value-${setting.key}`)}>
        {opt?.label ?? value}
      </span>
    )
  }

  return (
    <span className={styles.readonlyValue} {...testId(`setting-value-${setting.key}`)}>
      {value}
    </span>
  )
}
