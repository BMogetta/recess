import {
  EmojiPicker,
  type EmojiPickerListCategoryHeaderProps,
  type EmojiPickerListEmojiProps,
  type EmojiPickerListRowProps,
  getEmojiDetails,
} from 'frimousse'
import { type KeyboardEvent, useEffect, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import type { EmojiSkinTone } from '@/lib/preferences'
import { testId } from '@/utils/testId'
import styles from './EmojiPicker.module.css'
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
  /** Test id of the trigger; the parts derive theirs from it. */
  tid: string
  /** Popover id, for the section labels. */
  popId: string
  tone: EmojiSkinTone
  recents: EmojiWithSkins[]
  onChoose: (entry: EmojiWithSkins) => void
  onToneChange: (tone: EmojiSkinTone) => void
}

/**
 * The picker inside the emoji popover: frimousse with search, recents and
 * the skin tone row. It is its own chunk (`EmojiPickerButton` loads it
 * lazily), so frimousse stays out of the entry bundle.
 *
 * @package
 */
export function EmojiPickerPanel({
  tid,
  popId,
  tone,
  recents,
  onChoose: choose,
  onToneChange,
}: Props) {
  const { t, i18n } = useTranslation()
  const locale = i18n.language?.startsWith('es') ? 'es' : 'en'
  const search = useRef<HTMLInputElement>(null)

  // On the first open the popover focuses itself while this chunk loads.
  // Hand focus to the search once it is here, as the loaded picker gets it,
  // unless the player already moved focus somewhere else.
  useEffect(() => {
    const input = search.current
    const panel = input?.closest<HTMLElement>('[role="dialog"]')
    if (input && panel && document.activeElement === panel) input.focus({ preventScroll: true })
  }, [])

  function pickFromList(emoji: string) {
    // The details hold the untoned form and its toned variants, so the
    // recents row can follow later tone changes.
    const details = getEmojiDetails(emoji, { locale, emojibaseUrl: EMOJIBASE_URL })
    choose(details ? { emoji: details.emoji, skins: details.skins } : { emoji })
  }

  return (
    <EmojiPicker.Root
      className={styles.root}
      locale={locale}
      emojibaseUrl={EMOJIBASE_URL}
      skinTone={toPickerSkinTone(tone)}
      columns={COLUMNS}
      onEmojiSelect={e => pickFromList(e.emoji)}
    >
      <EmojiPicker.Search
        ref={search}
        className={`input ${styles.search}`}
        placeholder={t('emoji.search')}
        aria-label={t('emoji.search')}
        {...testId(`${tid}-search`)}
      />
      {recents.length > 0 && (
        <div className={styles.section}>
          <span className={styles.sectionTitle} id={`${popId}-recent`}>
            {t('emoji.recent')}
          </span>
          <RovingGroup
            className={styles.recents}
            aria-labelledby={`${popId}-recent`}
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
        <EmojiPicker.Loading className={styles.status}>{t('emoji.loading')}</EmojiPicker.Loading>
        <EmojiPicker.Empty className={styles.status}>{t('emoji.empty')}</EmojiPicker.Empty>
        <EmojiPicker.List
          className={styles.list}
          components={{ CategoryHeader, Row, Emoji: ListEmoji }}
        />
      </EmojiPicker.Viewport>
      <div className={styles.toneRow}>
        <span className={styles.sectionTitle} id={`${popId}-tone`}>
          {t('emoji.skinTone')}
        </span>
        <RovingGroup
          className={styles.tones}
          aria-labelledby={`${popId}-tone`}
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
                onClick={() => onToneChange(o.tone)}
                {...testId(`${tid}-tone-${o.tone}`)}
              >
                {o.swatch}
              </button>
            )
          })}
        </RovingGroup>
      </div>
    </EmojiPicker.Root>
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
