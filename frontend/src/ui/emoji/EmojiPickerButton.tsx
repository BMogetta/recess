import {
  EmojiPicker,
  type EmojiPickerListCategoryHeaderProps,
  type EmojiPickerListEmojiProps,
  type EmojiPickerListRowProps,
  getEmojiDetails,
} from 'frimousse'
import { type KeyboardEvent, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { usePlayerSettingChange } from '@/hooks/usePlayerSettingChange'
import type { EmojiSkinTone } from '@/lib/preferences'
import { useSettingsStore } from '@/stores/settingsStore'
import { Popover, usePopover } from '@/ui/popover'
import { testId } from '@/utils/testId'
import styles from './EmojiPicker.module.css'
import { addRecent, loadRecents, saveRecents } from './recents'
import {
  applySkinTone,
  type EmojiWithSkins,
  SKIN_TONE_LABEL_KEYS,
  SKIN_TONE_OPTIONS,
  toPickerSkinTone,
} from './skinTone'

/** Same-origin Emojibase data (vite-plugins/emojibase.ts). Never a CDN. */
const EMOJIBASE_URL = import.meta.env.VITE_EMOJIBASE_URL
const COLUMNS = 8

interface Props {
  /** Receives the emoji to insert, already in the sender's skin tone. */
  onSelect: (emoji: string) => void
  /** Test id of the trigger; the panel and its parts derive theirs from it. */
  testId: string
  disabled?: boolean
}

/**
 * Emoji button for a message input. Opens the picker in a popover above
 * the input (recently used, categories, search in the app language, skin
 * tone) and hands the chosen emoji to `onSelect`, closing the picker. The
 * caller inserts it, for example with `useInsertAtCaret`, which also moves
 * focus back to the input.
 */
export function EmojiPickerButton({ onSelect, testId: tid, disabled }: Props) {
  const { t, i18n } = useTranslation()
  const pop = usePopover()
  const locale = i18n.language?.startsWith('es') ? 'es' : 'en'
  const tone = useSettingsStore(s => s.settings.emoji_skin_tone)
  const changeSetting = usePlayerSettingChange()
  const [recents, setRecents] = useState<EmojiWithSkins[]>(() => loadRecents())

  function choose(entry: EmojiWithSkins) {
    // Read storage again: another picker (room chat and DMs can both be
    // mounted) may have added entries since this one loaded.
    const next = addRecent(loadRecents(), entry)
    setRecents(next)
    saveRecents(next)
    pop.close()
    onSelect(applySkinTone(entry, tone))
  }

  function pickFromList(emoji: string) {
    // The details hold the untoned form and its toned variants, so the
    // recents row can follow later tone changes.
    const details = getEmojiDetails(emoji, { locale, emojibaseUrl: EMOJIBASE_URL })
    choose(details ? { emoji: details.emoji, skins: details.skins } : { emoji })
  }

  return (
    <>
      <button
        type='button'
        className={styles.trigger}
        {...pop.triggerProps}
        aria-label={t('emoji.open')}
        title={t('emoji.open')}
        disabled={disabled}
        {...testId(tid)}
      >
        <svg
          aria-hidden='true'
          width='16'
          height='16'
          viewBox='0 0 24 24'
          fill='none'
          stroke='currentColor'
          strokeWidth='1.5'
          strokeLinecap='round'
        >
          <circle cx='12' cy='12' r='10' />
          <path d='M8 14s1.5 2 4 2 4-2 4-2' />
          <line x1='9' y1='9' x2='9.01' y2='9' />
          <line x1='15' y1='9' x2='15.01' y2='9' />
        </svg>
      </button>
      <Popover
        {...pop.popoverProps}
        placement='top-end'
        aria-label={t('emoji.picker')}
        className={styles.panel}
        testId={`${tid}-panel`}
      >
        <EmojiPicker.Root
          className={styles.root}
          locale={locale}
          emojibaseUrl={EMOJIBASE_URL}
          skinTone={toPickerSkinTone(tone)}
          columns={COLUMNS}
          onEmojiSelect={e => pickFromList(e.emoji)}
        >
          <EmojiPicker.Search
            className={`input ${styles.search}`}
            placeholder={t('emoji.search')}
            aria-label={t('emoji.search')}
            {...testId(`${tid}-search`)}
          />
          {recents.length > 0 && (
            <div className={styles.section}>
              <span className={styles.sectionTitle} id={`${pop.id}-recent`}>
                {t('emoji.recent')}
              </span>
              <RovingGroup
                className={styles.recents}
                aria-labelledby={`${pop.id}-recent`}
                tid={`${tid}-recents`}
              >
                {recents.map((entry, i) => {
                  const shown = applySkinTone(entry, tone)
                  return (
                    <button
                      key={entry.emoji}
                      type='button'
                      className={styles.emoji}
                      tabIndex={i === 0 ? 0 : -1}
                      aria-label={shown}
                      onClick={() => choose(entry)}
                    >
                      {shown}
                    </button>
                  )
                })}
              </RovingGroup>
            </div>
          )}
          <EmojiPicker.Viewport className={styles.viewport} {...testId(`${tid}-list`)}>
            <EmojiPicker.Loading className={styles.status}>
              {t('emoji.loading')}
            </EmojiPicker.Loading>
            <EmojiPicker.Empty className={styles.status}>{t('emoji.empty')}</EmojiPicker.Empty>
            <EmojiPicker.List
              className={styles.list}
              components={{ CategoryHeader, Row, Emoji: ListEmoji }}
            />
          </EmojiPicker.Viewport>
          <div className={styles.toneRow}>
            <span className={styles.sectionTitle} id={`${pop.id}-tone`}>
              {t('emoji.skinTone')}
            </span>
            <RovingGroup
              className={styles.tones}
              aria-labelledby={`${pop.id}-tone`}
              tid={`${tid}-tones`}
            >
              {SKIN_TONE_OPTIONS.map(o => {
                const selected = o.tone === tone
                return (
                  <button
                    key={o.tone}
                    type='button'
                    aria-pressed={selected}
                    aria-label={t(SKIN_TONE_LABEL_KEYS[o.tone])}
                    title={t(SKIN_TONE_LABEL_KEYS[o.tone])}
                    tabIndex={selected ? 0 : -1}
                    className={`${styles.emoji} ${styles.tone} ${selected ? styles.toneSelected : ''}`}
                    onClick={() => changeSetting('emoji_skin_tone', o.tone as EmojiSkinTone)}
                    {...testId(`${tid}-tone-${o.tone}`)}
                  >
                    {o.swatch}
                  </button>
                )
              })}
            </RovingGroup>
          </div>
        </EmojiPicker.Root>
      </Popover>
    </>
  )
}

/**
 * A toolbar is one tab stop for a row of buttons: the arrow keys, Home and
 * End move focus inside it (roving tabindex).
 */
function RovingGroup({
  className,
  tid,
  children,
  ...aria
}: {
  className: string
  tid: string
  'aria-labelledby': string
  children: React.ReactNode
}) {
  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const buttons = Array.from(e.currentTarget.querySelectorAll<HTMLButtonElement>('button'))
    const i = buttons.indexOf(e.target as HTMLButtonElement)
    if (i < 0) return
    let next = -1
    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') next = (i + 1) % buttons.length
    else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp')
      next = (i - 1 + buttons.length) % buttons.length
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = buttons.length - 1
    if (next < 0) return
    e.preventDefault()
    for (const [j, b] of buttons.entries()) b.tabIndex = j === next ? 0 : -1
    buttons[next].focus()
  }
  return (
    <div role='toolbar' className={className} onKeyDown={onKeyDown} {...aria} {...testId(tid)}>
      {children}
    </div>
  )
}

function CategoryHeader({ category, ...props }: EmojiPickerListCategoryHeaderProps) {
  return (
    <div {...props} className={styles.categoryHeader}>
      {category.label}
    </div>
  )
}

function Row({ children, ...props }: EmojiPickerListRowProps) {
  return (
    <div {...props} className={styles.row}>
      {children}
    </div>
  )
}

function ListEmoji({ emoji, ...props }: EmojiPickerListEmojiProps) {
  return (
    <button
      {...props}
      className={styles.emoji}
      data-active={emoji.isActive || undefined}
      aria-label={emoji.label}
    >
      {emoji.emoji}
    </button>
  )
}
