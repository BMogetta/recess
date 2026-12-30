import { useDebouncedCallback } from '@tanstack/react-pacer'
import { useFlag } from '@unleash/proxy-client-react'
import { useCallback, useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
import { DEFAULT_SETTINGS, Language, type PlayerSettingMap, playerSettings } from '@/lib/api'
import { Flags } from '@/lib/flags'
import {
  Accent,
  AllowGameInvites,
  AnimationSpeed,
  ColorVision,
  Density,
  FontFamily,
} from '@/lib/preferences'
import { deviceTimeZone } from '@/lib/quietHours'
import { getSkin, SKINS, type SkinId } from '@/lib/skins'
import { useSettingsStore } from '@/stores/settingsStore'
import { useAppStore } from '@/stores/store'
import { catchToAppError } from '@/utils/errors'
import { testId } from '@/utils/testId'
import { ModalOverlay } from './ModalOverlay'
import styles from './Settings.module.css'
import { useToast } from './Toast'

// ---------------------------------------------------------------------------
// Settings cache helpers (mirrors App.tsx)
// ---------------------------------------------------------------------------

const SETTINGS_CACHE_KEY = 'tf:settings'

function saveSettingsToCache(settings: Required<PlayerSettingMap>) {
  try {
    localStorage.setItem(SETTINGS_CACHE_KEY, JSON.stringify(settings))
  } catch {
    // localStorage unavailable — fail silently.
  }
}

// ---------------------------------------------------------------------------
// Main component
// ---------------------------------------------------------------------------

interface Props {
  onClose?: () => void
}

/** Settings in their modal dialog, as opened from the header's gear button. */
export function SettingsDialog({ onClose }: { onClose: () => void }) {
  return (
    <ModalOverlay onClose={onClose} className={styles.dialogOverlay}>
      <div
        className={styles.dialog}
        role='dialog'
        aria-modal='true'
        aria-labelledby='settings-title'
        {...testId('settings-dialog')}
      >
        <Settings onClose={onClose} />
      </div>
    </ModalOverlay>
  )
}

export function Settings({ onClose }: Props) {
  const player = useAppStore(s => s.player)!
  const settings = useSettingsStore(s => s.settings)
  const updateSetting = useSettingsStore(s => s.updateSetting)
  const toast = useToast()
  const { blockedPlayers, unblock, unblockPending } = useBlockPlayer()
  const { t } = useTranslation()
  // Default off: until an invite flow exists the option has nothing to block.
  const gameInvitesEnabled = useFlag(Flags.GameInvitesEnabled)
  // Animation speed none implies reduce motion.
  const motionOff = settings.animation_speed === AnimationSpeed.None
  const zoneOptions = useMemo(
    () =>
      timeZoneOptions(settings.time_zone, t('settings.timeZoneDevice', { zone: deviceTimeZone() })),
    [settings.time_zone, t],
  )

  // Debounced backend sync — fires 600ms after the last change.
  // Each call sends the full current settings object so rapid changes
  // don't cause partial writes.
  const syncToBackend = useDebouncedCallback(
    async (patch: PlayerSettingMap) => {
      const [err] = await playerSettings
        .update(player.id, patch)
        .then(r => [null, r] as const)
        .catch(e => [catchToAppError(e), null] as const)

      if (err) {
        toast.showError(err)
      }
    },
    { wait: 600 },
  )

  // Optimistic update + cache write + debounced backend sync.
  const change = useCallback(
    <K extends keyof PlayerSettingMap>(key: K, value: PlayerSettingMap[K]) => {
      updateSetting(key, value)
      const next = { ...useSettingsStore.getState().settings, [key]: value }
      saveSettingsToCache(next)
      syncToBackend(next)
    },
    [updateSetting, syncToBackend],
  )

  return (
    <div className={styles.root}>
      <header className={styles.header}>
        <h2 id='settings-title' className={styles.title}>
          {t('settings.title')}
        </h2>
        {onClose && (
          <button type='button' className='btn btn-ghost btn-sm' onClick={onClose}>
            ✕
          </button>
        )}
      </header>

      <div className={styles.sections}>
        {/* ── Appearance ── */}
        <Section title={t('settings.appearance')}>
          <div className={styles.row}>
            <div className={styles.rowLabel}>
              <span>{t('settings.theme')}</span>
              <span className={styles.rowDesc}>{t('settings.themeDescription')}</span>
            </div>
            <div className={styles.skinPicker}>
              {SKINS.map(skin => (
                <button
                  type='button'
                  key={skin.id}
                  className={`${styles.skinOption} ${settings.theme === skin.id ? styles.skinOptionActive : ''}`}
                  onClick={() => change('theme', skin.id)}
                  title={`${skin.name} — ${skin.description}`}
                  aria-label={skin.name}
                  aria-pressed={settings.theme === skin.id}
                  {...testId(`settings-theme-${skin.id}`)}
                >
                  <span
                    className={styles.skinSwatch}
                    style={{ background: skin.preview[0], borderColor: skin.preview[2] }}
                  />
                  <span className={styles.skinName}>{skin.name}</span>
                </button>
              ))}
            </div>
          </div>
          <AccentPicker
            theme={settings.theme}
            value={settings.accent}
            onChange={v => change('accent', v)}
          />
          <SelectRow
            label={t('settings.language')}
            description={t('settings.languageDescription')}
            value={settings.language}
            options={[
              { value: Language.En, label: 'English' },
              { value: Language.Es, label: 'Español' },
            ]}
            onChange={v => change('language', v as Language)}
            tid='settings-language'
          />
          <SelectRow
            label={t('settings.fontFamily')}
            description={t('settings.fontFamilyDescription')}
            value={settings.font_family}
            options={[
              { value: FontFamily.House, label: t('settings.fontFamilyHouse') },
              { value: FontFamily.Atkinson, label: t('settings.fontFamilyAtkinson') },
              { value: FontFamily.OpenDyslexic, label: t('settings.fontFamilyOpenDyslexic') },
              { value: FontFamily.Serif, label: t('settings.fontFamilySerif') },
            ]}
            onChange={v => change('font_family', v as FontFamily)}
            tid='settings-font-family'
          />
          <SelectRow
            label={t('settings.fontSize')}
            description={t('settings.fontSizeDescription')}
            value={settings.font_size}
            options={[
              { value: 'small', label: t('settings.fontSizeSmall') },
              { value: 'medium', label: t('settings.fontSizeMedium') },
              { value: 'large', label: t('settings.fontSizeLarge') },
            ]}
            onChange={v => change('font_size', v as PlayerSettingMap['font_size'])}
            tid='settings-font-size'
          />
          <SelectRow
            label={t('settings.density')}
            description={t('settings.densityDescription')}
            value={settings.density}
            options={[
              { value: Density.Comfortable, label: t('settings.densityComfortable') },
              { value: Density.Compact, label: t('settings.densityCompact') },
            ]}
            onChange={v => change('density', v as Density)}
            tid='settings-density'
          />
          <ToggleRow
            label={t('settings.highContrast')}
            description={t('settings.highContrastDescription')}
            checked={settings.high_contrast}
            onChange={v => change('high_contrast', v)}
            tid='settings-high-contrast'
          />
          <SelectRow
            label={t('settings.colorVision')}
            description={t('settings.colorVisionDescription')}
            value={settings.color_vision}
            options={[
              { value: ColorVision.Default, label: t('settings.colorVisionDefault') },
              { value: ColorVision.Protanopia, label: t('settings.colorVisionProtanopia') },
              { value: ColorVision.Deuteranopia, label: t('settings.colorVisionDeuteranopia') },
              { value: ColorVision.Tritanopia, label: t('settings.colorVisionTritanopia') },
            ]}
            onChange={v => change('color_vision', v as ColorVision)}
            tid='settings-color-vision'
          />
          <SelectRow
            label={t('settings.animationSpeed')}
            description={t('settings.animationSpeedDescription')}
            value={settings.animation_speed}
            options={[
              { value: AnimationSpeed.Normal, label: t('settings.animationSpeedNormal') },
              { value: AnimationSpeed.Fast, label: t('settings.animationSpeedFast') },
              { value: AnimationSpeed.None, label: t('settings.animationSpeedNone') },
            ]}
            onChange={v => change('animation_speed', v as AnimationSpeed)}
            tid='settings-animation-speed'
          />
          <ToggleRow
            label={t('settings.reduceMotion')}
            description={
              motionOff ? t('settings.reduceMotionImplied') : t('settings.reduceMotionDescription')
            }
            checked={settings.reduce_motion || motionOff}
            onChange={v => change('reduce_motion', v)}
            disabled={motionOff}
            tid='settings-reduce-motion'
          />
        </Section>

        {/* ── Gameplay ── */}
        <Section title={t('settings.gameplay')}>
          <ToggleRow
            label={t('settings.showMoveHints')}
            description={t('settings.showMoveHintsDescription')}
            checked={settings.show_move_hints}
            onChange={v => change('show_move_hints', v)}
            tid='settings-show-move-hints'
          />
          <ToggleRow
            label={t('settings.confirmMove')}
            description={t('settings.confirmMoveDescription')}
            checked={settings.confirm_move}
            onChange={v => change('confirm_move', v)}
            tid='settings-confirm-move'
          />
          <ToggleRow
            label={t('settings.showTimerWarning')}
            description={t('settings.showTimerWarningDescription')}
            checked={settings.show_timer_warning}
            onChange={v => change('show_timer_warning', v)}
            tid='settings-show-timer-warning'
          />
        </Section>

        {/* ── Notifications ── */}
        <Section title={t('notifications.title')}>
          <ToggleRow
            label={t('settings.notifyDm')}
            checked={settings.notify_dm}
            onChange={v => change('notify_dm', v)}
            tid='settings-notify-dm'
          />
          <ToggleRow
            label={t('settings.notifyGameInvite')}
            checked={settings.notify_game_invite}
            onChange={v => change('notify_game_invite', v)}
            tid='settings-notify-game-invite'
          />
          <ToggleRow
            label={t('settings.notifyFriendRequest')}
            checked={settings.notify_friend_request}
            onChange={v => change('notify_friend_request', v)}
            tid='settings-notify-friend-request'
          />
          <ToggleRow
            label={t('settings.notifySound')}
            checked={settings.notify_sound}
            onChange={v => change('notify_sound', v)}
            tid='settings-notify-sound'
          />
          <ToggleRow
            label={t('settings.dnd')}
            description={t('settings.dndDescription')}
            checked={settings.dnd_enabled}
            onChange={v => {
              // Pin the window to this device's zone the first time, so other
              // devices keep the same hours.
              if (v && !settings.time_zone) change('time_zone', deviceTimeZone())
              change('dnd_enabled', v)
            }}
            tid='settings-dnd'
          />
          <QuietHoursRow
            start={settings.dnd_start}
            end={settings.dnd_end}
            disabled={!settings.dnd_enabled}
            onChange={(key, v) => change(key, v)}
          />
          <SelectRow
            label={t('settings.timeZone')}
            description={t('settings.timeZoneDescription')}
            value={settings.time_zone}
            options={zoneOptions}
            onChange={v => change('time_zone', v)}
            disabled={!settings.dnd_enabled}
            tid='settings-time-zone'
          />
        </Section>

        {/* ── Audio ── */}
        <Section title={t('settings.sound')}>
          <ToggleRow
            label={t('settings.muteAll')}
            checked={settings.mute_all}
            onChange={v => change('mute_all', v)}
            tid='settings-mute-all'
          />
          <VolumeRow
            label={t('settings.masterVolume')}
            value={settings.volume_master}
            onChange={v => change('volume_master', v)}
          />
          <VolumeRow
            label={t('settings.sfxVolume')}
            value={settings.volume_sfx}
            onChange={v => change('volume_sfx', v)}
          />
          <VolumeRow
            label={t('settings.uiVolume')}
            value={settings.volume_ui}
            onChange={v => change('volume_ui', v)}
          />
          <VolumeRow
            label={t('settings.notificationVolume')}
            value={settings.volume_notifications}
            onChange={v => change('volume_notifications', v)}
          />
          <VolumeRow
            label={t('settings.musicVolume')}
            value={settings.volume_music}
            onChange={v => change('volume_music', v)}
          />
        </Section>

        {/* ── Privacy ── */}
        <Section title={t('settings.social')}>
          <ToggleRow
            label={t('settings.showOnlineStatus')}
            description={t('settings.showOnlineStatusDescription')}
            checked={settings.show_online_status}
            onChange={v => change('show_online_status', v)}
            tid='settings-show-online-status'
          />
          <SelectRow
            label={t('settings.allowDms')}
            value={settings.allow_dms}
            options={[
              { value: 'anyone', label: t('settings.allowDmsAnyone') },
              { value: 'friends_only', label: t('settings.allowDmsFriendsOnly') },
              { value: 'nobody', label: t('settings.allowDmsNobody') },
            ]}
            onChange={v => change('allow_dms', v as PlayerSettingMap['allow_dms'])}
            tid='settings-allow-dms'
          />
          {/* Hidden until game invites exist: nothing creates invites yet, so
              the option would have nothing to block. */}
          {gameInvitesEnabled && (
            <SelectRow
              label={t('settings.allowGameInvites')}
              description={t('settings.allowGameInvitesDescription')}
              value={settings.allow_game_invites}
              options={[
                { value: AllowGameInvites.Anyone, label: t('settings.allowGameInvitesAnyone') },
                {
                  value: AllowGameInvites.FriendsOnly,
                  label: t('settings.allowGameInvitesFriendsOnly'),
                },
              ]}
              onChange={v => change('allow_game_invites', v as AllowGameInvites)}
              tid='settings-allow-game-invites'
            />
          )}
        </Section>

        {/* ── Blocked Players ── */}
        <Section
          title={t('settings.blockedPlayers')}
          note={blockedPlayers.length === 0 ? undefined : t('settings.blockedPlayersDescription')}
        >
          {blockedPlayers.length === 0 ? (
            <p className={styles.emptyBlocked}>{t('settings.noBlockedPlayers')}</p>
          ) : (
            blockedPlayers.map(bp => (
              <div key={bp.id} className={styles.blockedRow} {...testId(`blocked-player-${bp.id}`)}>
                {bp.avatar_url && (
                  <img src={bp.avatar_url} alt='' className={styles.blockedAvatar} />
                )}
                <span className={styles.blockedName}>{bp.username}</span>
                <button
                  type='button'
                  className='btn btn-ghost btn-sm'
                  onClick={() => unblock(bp.id)}
                  disabled={unblockPending}
                  {...testId(`unblock-btn-${bp.id}`)}
                >
                  {unblockPending ? '...' : t('settings.unblock')}
                </button>
              </div>
            ))
          )}
        </Section>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Section wrapper
// ---------------------------------------------------------------------------

function Section({
  title,
  note,
  children,
}: {
  title: string
  note?: string
  children: React.ReactNode
}) {
  return (
    <section className={styles.section}>
      <p className={`label ${styles.sectionTitle}`}>{title}</p>
      {note && <p className={styles.sectionNote}>{note}</p>}
      <div className={styles.rows}>{children}</div>
    </section>
  )
}

// ---------------------------------------------------------------------------
// Toggle row
// ---------------------------------------------------------------------------

function ToggleRow({
  label,
  description,
  checked,
  onChange,
  disabled,
  tid,
}: {
  label: string
  description?: string
  checked: boolean
  onChange: (v: boolean) => void
  disabled?: boolean
  tid?: string
}) {
  return (
    <div className={`${styles.row} ${disabled ? styles.rowDisabled : ''}`}>
      <div className={styles.rowLabel}>
        <span>{label}</span>
        {description && <span className={styles.rowDesc}>{description}</span>}
      </div>
      <button
        type='button'
        role='switch'
        aria-checked={checked}
        className={`${styles.toggle} ${checked ? styles.toggleOn : ''}`}
        onClick={() => !disabled && onChange(!checked)}
        disabled={disabled}
        aria-label={label}
        {...(tid ? testId(tid) : {})}
      >
        <span className={styles.toggleThumb} />
      </button>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Select row
// ---------------------------------------------------------------------------

function SelectRow({
  label,
  description,
  value,
  options,
  onChange,
  disabled,
  tid,
}: {
  label: string
  description?: string
  value: string | undefined
  options: { value: string; label: string; disabled?: boolean }[]
  onChange: (v: string) => void
  disabled?: boolean
  tid?: string
}) {
  return (
    <div className={`${styles.row} ${disabled ? styles.rowDisabled : ''}`}>
      <div className={styles.rowLabel}>
        <span>{label}</span>
        {description && <span className={styles.rowDesc}>{description}</span>}
      </div>
      <select
        className={styles.select}
        aria-label={label}
        value={value ?? ''}
        onChange={e => onChange(e.target.value)}
        disabled={disabled}
        {...(tid ? testId(tid) : {})}
      >
        {options.map(o => (
          <option key={o.value} value={o.value} disabled={o.disabled}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Volume row — mute toggle + slider
// ---------------------------------------------------------------------------

function VolumeRow({
  label,
  value,
  onChange,
  disabled,
}: {
  label: string
  value: number
  onChange: (v: number) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const muted = value === 0

  return (
    <div className={`${styles.row} ${styles.volumeRow} ${disabled ? styles.rowDisabled : ''}`}>
      <span className={styles.volumeLabel}>{label}</span>
      <div className={styles.volumeControls}>
        <button
          type='button'
          className={`${styles.muteBtn} ${muted ? styles.muteBtnActive : ''}`}
          onClick={() =>
            !disabled &&
            onChange(
              muted
                ? ((DEFAULT_SETTINGS[
                    label.toLowerCase().replace(' ', '_') as keyof typeof DEFAULT_SETTINGS
                  ] as number) ?? 1.0)
                : 0,
            )
          }
          disabled={disabled}
          aria-label={muted ? t('settings.unmute', { label }) : t('settings.mute', { label })}
          title={muted ? t('settings.unmute', { label }) : t('settings.mute', { label })}
        >
          {muted ? '🔇' : '🔊'}
        </button>
        <input
          type='range'
          min={0}
          max={1}
          step={0.01}
          value={value}
          disabled={disabled || muted}
          className={styles.slider}
          onChange={e => !disabled && onChange(parseFloat(e.target.value))}
          aria-label={t('settings.volumeOf', { label })}
        />
        <span className={styles.volumeValue}>{Math.round(value * 100)}%</span>
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Accent picker: the curated accents of the current theme
// ---------------------------------------------------------------------------

const ACCENT_LABEL_KEYS: Record<Accent, string> = {
  default: 'settings.accentDefault',
  rose: 'settings.accentRose',
  teal: 'settings.accentTeal',
  azure: 'settings.accentAzure',
  violet: 'settings.accentViolet',
}

function AccentPicker({
  theme,
  value,
  onChange,
}: {
  theme: string
  value: string
  onChange: (v: Accent) => void
}) {
  const { t } = useTranslation()
  const labelId = useId()
  const dataTheme = getSkin(theme as SkinId).dataTheme
  return (
    <div className={styles.row}>
      <div className={styles.rowLabel}>
        <span id={labelId}>{t('settings.accent')}</span>
        <span className={styles.rowDesc}>{t('settings.accentDescription')}</span>
      </div>
      <fieldset className={styles.accentPicker} aria-labelledby={labelId}>
        {Object.values(Accent).map(accent => (
          <button
            type='button'
            key={accent}
            className={`${styles.accentOption} ${value === accent ? styles.accentOptionActive : ''}`}
            onClick={() => onChange(accent)}
            aria-label={t(ACCENT_LABEL_KEYS[accent])}
            title={t(ACCENT_LABEL_KEYS[accent])}
            aria-pressed={value === accent}
            {...testId(`settings-accent-${accent}`)}
          >
            {/* The swatch carries the theme and accent attributes, so the same
                preferences.css rules that recolour the app colour it. */}
            <span
              className={styles.accentSwatch}
              data-theme={dataTheme}
              data-accent={accent === Accent.Default ? undefined : accent}
            />
          </button>
        ))}
      </fieldset>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Do-not-disturb window: two time inputs
// ---------------------------------------------------------------------------

function QuietHoursRow({
  start,
  end,
  disabled,
  onChange,
}: {
  start: string
  end: string
  disabled: boolean
  onChange: (key: 'dnd_start' | 'dnd_end', value: string) => void
}) {
  const { t } = useTranslation()
  const startId = useId()
  const endId = useId()
  return (
    <div className={`${styles.row} ${styles.quietRow} ${disabled ? styles.rowDisabled : ''}`}>
      <div className={styles.quietHours}>
        <label htmlFor={startId} className={styles.timeField}>
          <span>{t('settings.dndStart')}</span>
          <input
            id={startId}
            type='time'
            className={styles.timeInput}
            value={start}
            disabled={disabled}
            // An emptied input sends ''; keep the stored time until a new one.
            onChange={e => e.target.value && onChange('dnd_start', e.target.value)}
            {...testId('settings-dnd-start')}
          />
        </label>
        <label htmlFor={endId} className={styles.timeField}>
          <span>{t('settings.dndEnd')}</span>
          <input
            id={endId}
            type='time'
            className={styles.timeInput}
            value={end}
            disabled={disabled}
            onChange={e => e.target.value && onChange('dnd_end', e.target.value)}
            {...testId('settings-dnd-end')}
          />
        </label>
      </div>
      {!disabled && start === end && (
        <p className={styles.hint} role='status' {...testId('settings-dnd-same-time')}>
          {t('settings.dndSameTime')}
        </p>
      )}
    </div>
  )
}

/** IANA zones the browser knows, the device option first ('' = device). */
function timeZoneOptions(current: string, deviceLabel: string) {
  // Intl.supportedValuesOf is ES2022, newer than the configured lib.
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: 'timeZone') => string[] }
  const zones: string[] = intl.supportedValuesOf?.('timeZone') ?? []
  const list = current && !zones.includes(current) ? [current, ...zones] : zones
  return [
    { value: '', label: deviceLabel },
    ...list.map(z => ({ value: z, label: z.replace(/_/g, ' ') })),
  ]
}
