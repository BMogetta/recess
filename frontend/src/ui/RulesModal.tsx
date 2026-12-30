import { type KeyboardEvent, useId, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { GAME_RULES } from '@/games/registry'
import { useFocusTrap } from '@/hooks/useFocusTrap'
import { useMediaQuery } from '@/hooks/useMediaQuery'
import { testId } from '@/utils/testId'
import { ModalOverlay } from './ModalOverlay'
import { Popover, usePopover } from './popover'
import styles from './RulesModal.module.css'
import { rememberRulesGame } from './rulebook/rulesGame'

/** Below this width the game index collapses into a picker (same as the CSS). */
const COMPACT_QUERY = '(max-width: 768px)'

interface Props {
  /** Game to open on. Unknown or missing ids open the first game. */
  initialGameId?: string
  /** Game of the page the rulebook was opened from; it gets a "Playing now" tag. */
  contextGameId?: string
  /**
   * Opaque per-game context forwarded to the active rules component.
   * Current use: Root Access consumes the local player's hand as string IDs.
   * Typed as string[] here so the modal stays game-agnostic; each game's
   * rules component narrows to its own card-name union internally.
   */
  handCards?: string[]
  onClose: () => void
}

interface IndexEntry {
  id: string
  name: string
}

/**
 * The rulebook: a dialog with a searchable index of games beside the
 * selected game's rules. On narrow screens the index collapses into a
 * picker above the rules.
 */
export function RulesModal({ initialGameId, contextGameId, handCards, onClose }: Props) {
  const { t } = useTranslation()
  const trapRef = useFocusTrap<HTMLDivElement>()
  const compact = useMediaQuery(COMPACT_QUERY)
  const uid = useId()
  const pageRef = useRef<HTMLElement>(null)

  const entries: IndexEntry[] = useMemo(
    () =>
      GAME_RULES.map(e => ({
        id: e.id,
        name: t(`lobby.gameNames.${e.id}`, { defaultValue: e.label }),
      })),
    [t],
  )
  const [activeId, setActiveId] = useState(() =>
    GAME_RULES.some(e => e.id === initialGameId) ? initialGameId! : GAME_RULES[0]?.id,
  )
  const active = GAME_RULES.find(e => e.id === activeId)
  const activeName = entries.find(e => e.id === activeId)?.name ?? ''

  function select(id: string) {
    setActiveId(id)
    rememberRulesGame(id)
    pageRef.current?.scrollTo?.({ top: 0 })
  }

  const tabId = (id: string) => `${uid}-tab-${id}`
  const panelId = `${uid}-panel`
  const headingId = `${uid}-heading`

  return (
    <ModalOverlay onClose={onClose}>
      <div
        ref={trapRef}
        className={styles.modal}
        role='dialog'
        aria-modal='true'
        aria-labelledby='rules-modal-title'
        {...testId('rules-modal')}
      >
        <header className={styles.header}>
          <h2 className={styles.title} id='rules-modal-title'>
            {t('rules.title')}
          </h2>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onClose}
            aria-label={t('common.close')}
          >
            ✕
          </button>
        </header>

        {compact && (
          <div className={styles.pickerRow}>
            <GamePicker
              entries={entries}
              activeId={activeId}
              activeName={activeName}
              contextGameId={contextGameId}
              onSelect={select}
            />
          </div>
        )}

        <div className={styles.body}>
          {!compact && (
            <nav className={styles.index} aria-label={t('rules.games')}>
              <GameIndex
                variant='tabs'
                entries={entries}
                activeId={activeId}
                contextGameId={contextGameId}
                onSelect={select}
                itemId={tabId}
                controls={panelId}
              />
            </nav>
          )}

          <section
            ref={pageRef}
            id={panelId}
            className={styles.page}
            role={compact ? 'region' : 'tabpanel'}
            // The heading always exists; the active tab may be filtered out.
            aria-labelledby={headingId}
            // Scrollable region: keyboard users can focus it to scroll.
            tabIndex={0}
            {...testId('rules-page')}
          >
            <div className={styles.pageInner}>
              <div className={styles.pageHead}>
                <h3 className={styles.gameName} id={headingId}>
                  {activeName}
                </h3>
                {contextGameId === activeId && (
                  <span className={styles.playingTag}>{t('rules.playingNow')}</span>
                )}
              </div>
              {active && <active.component handCards={handCards} />}
            </div>
          </section>
        </div>
      </div>
    </ModalOverlay>
  )
}

// ── Index ──────────────────────────────────────────────────────────────────

interface GameIndexProps {
  /** Tabs beside the page (wide) or a listbox inside the picker (compact). */
  variant: 'tabs' | 'listbox'
  entries: IndexEntry[]
  activeId?: string
  contextGameId?: string
  onSelect: (id: string) => void
  itemId?: (id: string) => string
  controls?: string
}

function GameIndex({
  variant,
  entries,
  activeId,
  contextGameId,
  onSelect,
  itemId,
  controls,
}: GameIndexProps) {
  const { t } = useTranslation()
  const [query, setQuery] = useState('')
  const listRef = useRef<HTMLDivElement>(null)
  const searchId = useId()

  const q = query.trim().toLowerCase()
  const visible = q
    ? entries.filter(e => e.name.toLowerCase().includes(q) || e.id.includes(q))
    : entries
  const isTabs = variant === 'tabs'
  // Roving tab stop: the selected game when it is visible, else the first.
  const tabStop = visible.some(e => e.id === activeId) ? activeId : visible[0]?.id

  const entryClass = (id: string) => `${styles.entry} ${id === activeId ? styles.entryActive : ''}`
  const entryLabel = (entry: IndexEntry) => (
    <>
      <span className={styles.entryName}>{entry.name}</span>
      {entry.id === contextGameId && (
        <span className={styles.entryContext}>{t('rules.playingNow')}</span>
      )}
    </>
  )

  function items(): HTMLElement[] {
    return Array.from(listRef.current?.querySelectorAll<HTMLElement>('[data-game]') ?? [])
  }

  function onListKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const list = items()
    const i = list.indexOf(document.activeElement as HTMLElement)
    let next: HTMLElement | undefined
    if (e.key === 'ArrowDown') next = list[Math.min(i + 1, list.length - 1)]
    else if (e.key === 'ArrowUp') next = i <= 0 ? undefined : list[i - 1]
    else if (e.key === 'Home') next = list[0]
    else if (e.key === 'End') next = list[list.length - 1]
    else return
    e.preventDefault()
    if (!next && e.key === 'ArrowUp') {
      document.getElementById(searchId)?.focus()
      return
    }
    next?.focus()
    // Tabs follow focus; listbox options wait for Enter or a click.
    if (isTabs && next?.dataset.game) onSelect(next.dataset.game)
  }

  function onSearchKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      const first = items()[0]
      first?.focus()
      if (isTabs && first?.dataset.game) onSelect(first.dataset.game)
    } else if (e.key === 'Enter' && visible.length > 0) {
      e.preventDefault()
      onSelect(visible[0].id)
    }
  }

  return (
    <div className={styles.indexInner}>
      <label htmlFor={searchId} className={styles.srOnly}>
        {t('rules.findGame')}
      </label>
      <input
        id={searchId}
        type='search'
        className={`input ${styles.search}`}
        placeholder={t('rules.findGame')}
        value={query}
        onChange={e => setQuery(e.target.value)}
        onKeyDown={onSearchKeyDown}
        autoComplete='off'
        {...testId('rules-search')}
      />

      {isTabs ? (
        <div
          ref={listRef}
          className={styles.list}
          role='tablist'
          aria-orientation='vertical'
          aria-label={t('rules.games')}
          onKeyDown={onListKeyDown}
        >
          {visible.map(entry => (
            <button
              type='button'
              key={entry.id}
              id={itemId?.(entry.id)}
              data-game={entry.id}
              role='tab'
              aria-selected={entry.id === activeId}
              aria-controls={controls}
              tabIndex={entry.id === tabStop ? 0 : -1}
              className={entryClass(entry.id)}
              onClick={() => onSelect(entry.id)}
              {...testId(`rules-tab-${entry.id}`)}
            >
              {entryLabel(entry)}
            </button>
          ))}
        </div>
      ) : (
        <div
          ref={listRef}
          className={styles.list}
          role='listbox'
          aria-label={t('rules.games')}
          onKeyDown={onListKeyDown}
        >
          {visible.map(entry => (
            <div
              key={entry.id}
              data-game={entry.id}
              role='option'
              aria-selected={entry.id === activeId}
              tabIndex={entry.id === tabStop ? 0 : -1}
              className={entryClass(entry.id)}
              onClick={() => onSelect(entry.id)}
              onKeyDown={e => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault()
                  onSelect(entry.id)
                }
              }}
              {...testId(`rules-tab-${entry.id}`)}
            >
              {entryLabel(entry)}
            </div>
          ))}
        </div>
      )}
      {visible.length === 0 && (
        <p className={styles.noMatch} role='status'>
          {t('rules.noMatch', { query: query.trim() })}
        </p>
      )}
    </div>
  )
}

// ── Compact picker ─────────────────────────────────────────────────────────

interface GamePickerProps {
  entries: IndexEntry[]
  activeId?: string
  activeName: string
  contextGameId?: string
  onSelect: (id: string) => void
}

function GamePicker({ entries, activeId, activeName, contextGameId, onSelect }: GamePickerProps) {
  const { t } = useTranslation()
  const pop = usePopover({ kind: 'dialog' })
  const position = entries.findIndex(e => e.id === activeId) + 1

  return (
    <>
      <button
        type='button'
        className={styles.picker}
        {...pop.triggerProps}
        aria-label={`${t('rules.chooseGame')}: ${activeName}`}
        {...testId('rules-game-picker')}
      >
        <span className={styles.pickerName}>{activeName}</span>
        <span className={styles.pickerMeta}>
          {t('rules.position', { current: position, total: entries.length })}
        </span>
        <span aria-hidden='true' className={styles.pickerCaret}>
          ▾
        </span>
      </button>
      <Popover
        {...pop.popoverProps}
        placement='bottom-start'
        matchAnchorWidth={true}
        className={styles.pickerPanel}
        aria-label={t('rules.chooseGame')}
        testId='rules-game-picker-panel'
      >
        <GameIndex
          variant='listbox'
          entries={entries}
          activeId={activeId}
          contextGameId={contextGameId}
          onSelect={id => {
            onSelect(id)
            pop.anchorRef.current?.focus()
            pop.close()
          }}
        />
      </Popover>
    </>
  )
}
