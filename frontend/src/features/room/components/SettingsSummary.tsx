import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import type { LobbySetting } from '@/lib/schema-generated.zod'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

interface Props {
  descriptors: LobbySetting[]
  values: Record<string, string>
}

function displayValue(setting: LobbySetting, value: string): string {
  if (setting.type === 'select' && setting.options) {
    return setting.options.find(o => o.value === value)?.label ?? value
  }
  return value
}

/** Read-only glance at the table's rules; the Settings tool changes them. */
export function SettingsSummary({ descriptors, values }: Props) {
  const { t } = useTranslation()
  const titleId = useId()
  if (descriptors.length === 0) return null
  return (
    <section className={styles.summary} aria-labelledby={titleId} {...testId('settings-summary')}>
      <h2 id={titleId} className={styles.asideTitle}>
        {t('room.gameSettings')}
      </h2>
      <dl className={styles.summaryList}>
        {descriptors.map(s => (
          <div key={s.key} className={styles.summaryRow}>
            <dt>{s.label}</dt>
            <dd {...testId(`settings-summary-${s.key}`)}>
              {displayValue(s, values[s.key] ?? s.default)}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
