import {
  type AppHotkey,
  type AppHotkeyBinding,
  detectPlatform,
  type HotkeyChord,
  type HotkeyPlatform,
  resolveHotkeys,
  useDefaultHotkeysOptions,
  useFormatForDisplay,
} from '@tanstack/react-hotkeys'
import type { TFunction } from 'i18next'
import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'
import styles from './Keycaps.module.css'
import { NAMED_KEYS, type ShortcutChord, type ShortcutKey } from './types'

/** The platform hotkeys resolve on: the provider's, or detection. */
export function useHotkeyPlatform(): HotkeyPlatform {
  return useDefaultHotkeysOptions().platform ?? detectPlatform()
}

/**
 * What an action does, from the i18n key in its `meta.name`. Numbered
 * actions (hand card 3, square 7) pass the trailing number of their id as
 * `n`.
 */
export function actionLabel(appHotkey: AppHotkey, t: TFunction): string {
  const n = /(\d+)$/.exec(appHotkey.id)?.[1]
  return t(appHotkey.meta?.name ?? appHotkey.id, { n })
}

/** The keys of a rebindable action, every alternate joined by "or". */
export function HotkeyKeys({ binding }: { binding: AppHotkeyBinding }) {
  const { t } = useTranslation()
  const format = useFormatForDisplay()
  const platform = useHotkeyPlatform()
  const chords =
    binding == null ? [] : (resolveHotkeys(binding, platform) as unknown as readonly HotkeyChord[])
  if (chords.length === 0) return <span className={styles.unset}>{t('shortcuts.unset')}</span>
  // Words for the keys TanStack draws as symbols everywhere (↵, ␣).
  const keyLabels = {
    Enter: t('shortcuts.keys.enter'),
    Space: t('shortcuts.keys.space'),
    Escape: t('shortcuts.keys.escape'),
  }
  return (
    <span className={styles.keys}>
      {chords.map((chord, i) => (
        <Fragment key={chord}>
          {i > 0 && <span className={styles.or}>{t('shortcuts.or')}</span>}
          <Caps parts={format(chord, { parts: true, keyLabels })} />
        </Fragment>
      ))}
    </span>
  )
}

/** The keys of a fixed shortcut, each alternate joined by "or". */
export function FixedKeys({ keys }: { keys: readonly ShortcutChord[] }) {
  const { t } = useTranslation()
  return (
    <span className={styles.keys}>
      {keys.map((chord, i) => (
        <Fragment key={chord.join('+')}>
          {i > 0 && <span className={styles.or}>{t('shortcuts.or')}</span>}
          <Caps parts={chord.map(k => namedKeyLabel(k, t))} />
        </Fragment>
      ))}
    </span>
  )
}

function Caps({ parts }: { parts: readonly string[] }) {
  return (
    // Key names read left to right even on a right-to-left page.
    <span className={styles.chord} dir='ltr'>
      {parts.map((part, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: a chord never reorders
        <Fragment key={i}>
          {i > 0 && <span className={styles.plus}>+</span>}
          <kbd className={styles.kbd}>{part}</kbd>
        </Fragment>
      ))}
    </span>
  )
}

function namedKeyLabel(key: ShortcutKey, t: TFunction): string {
  return key in NAMED_KEYS ? t(NAMED_KEYS[key as keyof typeof NAMED_KEYS]) : key
}
