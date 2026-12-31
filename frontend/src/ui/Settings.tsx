import { useFlag } from '@unleash/proxy-client-react'
import type { TFunction } from 'i18next'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { APP_HOTKEYS } from '@/features/shortcuts/catalog'
import { KeyboardBindings } from '@/features/shortcuts/KeyboardBindings'
import { useBlockPlayer } from '@/hooks/useBlockPlayer'
import { useMediaQuery } from '@/hooks/useMediaQuery'
import { usePlayerSettingChange } from '@/hooks/usePlayerSettingChange'
import { DEFAULT_SETTINGS, Language, type PlayerSettingMap } from '@/lib/api'
import { Flags } from '@/lib/flags'
import {
  Accent,
  AllowGameInvites,
  AnimationSpeed,
  ColorVision,
  CursorStyle,
  Density,
  type EmojiSkinTone,
  FontFamily,
  FriendsEntry,
  HandCardSize,
  TablePerspective,
  TableStyle,
  UiSoundProfile,
} from '@/lib/preferences'
import { deviceTimeZone } from '@/lib/quietHours'
import { LOBBY_MUSIC_OFF, LOBBY_MUSIC_PROFILES, type LobbyMusicSetting } from '@/lib/sfx'
import { getSkin, SKINS, type SkinId } from '@/lib/skins'
import { useSettingsStore } from '@/stores/settingsStore'
import { testId } from '@/utils/testId'
import { Avatar } from './avatar'
import { SKIN_TONE_LABEL_KEYS, SKIN_TONE_OPTIONS } from './emoji/skinTone'
import { Icon, type IconName } from './icons'
import { ModalOverlay } from './ModalOverlay'
import styles from './Settings.module.css'

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

export type SettingsCategory =
  'appearance' | 'accessibility' | 'gameplay' | 'keyboard' | 'sound' | 'notifications' | 'privacy'

const CATEGORIES: { id: SettingsCategory; labelKey: string; icon: IconName }[] = [
  { id: 'appearance', labelKey: 'settings.appearance', icon: 'palette' },
  { id: 'accessibility', labelKey: 'settings.accessibility', icon: 'accessibility' },
  { id: 'gameplay', labelKey: 'settings.gameplay', icon: 'dice' },
  { id: 'keyboard', labelKey: 'settings.keyboard.title', icon: 'keyboard' },
  { id: 'sound', labelKey: 'settings.sound', icon: 'volume' },
  { id: 'notifications', labelKey: 'notifications.title', icon: 'bell' },
  { id: 'privacy', labelKey: 'settings.privacy', icon: 'shield-check' },
]

// Same breakpoint as the phone rules in Settings.module.css: below it the
// dialog is a full-screen sheet that lists the categories, then drills in.
const PHONE_QUERY = '(max-width: 640px)'

const LANGUAGE_OPTIONS = [
  { value: Language.En, label: 'English' },
  { value: Language.Es, label: 'Español' },
]

const FONT_SIZE_KEYS: Record<string, string> = {
  small: 'settings.fontSizeSmall',
  medium: 'settings.fontSizeMedium',
  large: 'settings.fontSizeLarge',
}

const DENSITY_KEYS: Record<Density, string> = {
  comfortable: 'settings.densityComfortable',
  compact: 'settings.densityCompact',
}

const COLOR_VISION_KEYS: Record<ColorVision, string> = {
  default: 'settings.colorVisionDefault',
  protanopia: 'settings.colorVisionProtanopia',
  deuteranopia: 'settings.colorVisionDeuteranopia',
  tritanopia: 'settings.colorVisionTritanopia',
}

const ALLOW_DMS_KEYS: Record<string, string> = {
  anyone: 'settings.allowDmsAnyone',
  friends_only: 'settings.allowDmsFriendsOnly',
  nobody: 'settings.allowDmsNobody',
}

/** One line per category for the phone list, built from the live settings. */
export function categorySummaries(
  s: Required<PlayerSettingMap>,
  blockedCount: number,
  t: TFunction,
): Record<SettingsCategory, string> {
  const onOff = (v: boolean) => t(v ? 'settings.summary.on' : 'settings.summary.off')
  const language = LANGUAGE_OPTIONS.find(o => o.value === s.language)?.label ?? s.language
  const accessibility = [
    t('settings.summary.textSize', { size: t(FONT_SIZE_KEYS[s.font_size] ?? s.font_size) }),
    s.high_contrast && t('settings.summary.highContrast'),
    // The condition name alone ("Protanopia"), without its explanation.
    s.color_vision !== ColorVision.Default &&
      t(COLOR_VISION_KEYS[s.color_vision]).split(' ')[0].toLowerCase(),
    (s.reduce_motion || s.animation_speed === AnimationSpeed.None) &&
      t('settings.summary.reducedMotion'),
  ]
  // The same toggles the Notifications category shows.
  const notifyToggles = [s.notify_dm, s.notify_game_invite, s.notify_friend_request]
  const notifyOn = notifyToggles.filter(Boolean)
  return {
    appearance: [getSkin(s.theme as SkinId).name, t(DENSITY_KEYS[s.density]), language].join(', '),
    accessibility: accessibility.filter(Boolean).join(', '),
    gameplay: t('settings.summary.gameplay', {
      hints: onOff(s.show_move_hints),
      confirm: onOff(s.confirm_move),
      timer: onOff(s.show_timer_warning),
    }),
    keyboard: t('settings.summary.keyboard', {
      // Ids this build does not know are kept but do not count.
      count: Object.keys(s.hotkeys).filter(id => id in APP_HOTKEYS).length,
      single: onOff(s.single_key_shortcuts),
    }),
    sound: s.mute_all
      ? t('settings.summary.muted')
      : t('settings.summary.master', { volume: Math.round(s.volume_master * 100) }),
    notifications: s.dnd_enabled
      ? t('settings.summary.quiet', { start: s.dnd_start, end: s.dnd_end })
      : t('settings.summary.notifications', {
          on: notifyOn.length,
          total: notifyToggles.length,
          sound: onOff(s.notify_sound),
        }),
    privacy: t('settings.summary.privacy', {
      dms: t(ALLOW_DMS_KEYS[s.allow_dms] ?? s.allow_dms).toLowerCase(),
      blocked: blockedCount,
    }),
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
  const settings = useSettingsStore(s => s.settings)
  const change = usePlayerSettingChange()
  const { blockedPlayers, blockedError, retryBlocked, unblock, unblockPending } = useBlockPlayer()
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

  // Desktop shows the sidebar and the selected category side by side. A phone
  // shows the category list first and one category after a tap (detail).
  const isPhone = useMediaQuery(PHONE_QUERY)
  const [category, setCategory] = useState<SettingsCategory>('appearance')
  const [detail, setDetail] = useState(false)
  const navRef = useRef<HTMLElement>(null)
  const backRef = useRef<HTMLButtonElement>(null)
  // Where focus goes once the next view has rendered.
  const pendingFocus = useRef<'back' | SettingsCategory | null>(null)
  const uid = useId()
  const headingId = `${uid}-heading`

  useEffect(() => {
    const target = pendingFocus.current
    if (!target) return
    pendingFocus.current = null
    if (target === 'back') backRef.current?.focus()
    else navRef.current?.querySelector<HTMLButtonElement>(`[data-category="${target}"]`)?.focus()
  })

  // Crossing the phone breakpoint (rotation, resize) unmounts the focused
  // element; put focus back on the matching control instead of <body>.
  const layoutSeen = useRef(false)
  // biome-ignore lint/correctness/useExhaustiveDependencies: runs on layout switches only
  useEffect(() => {
    if (!layoutSeen.current) {
      layoutSeen.current = true
      return
    }
    if (document.activeElement && document.activeElement !== document.body) return
    if (isPhone && detail) backRef.current?.focus()
    else navRef.current?.querySelector<HTMLButtonElement>(`[data-category="${category}"]`)?.focus()
  }, [isPhone])

  const openCategory = (id: SettingsCategory) => {
    setCategory(id)
    if (isPhone) {
      setDetail(true)
      pendingFocus.current = 'back'
    }
  }

  const backToList = () => {
    setDetail(false)
    pendingFocus.current = category
  }

  // Arrow keys, Home and End move between the category buttons.
  const onNavKeyDown = (e: React.KeyboardEvent<HTMLElement>) => {
    const buttons = Array.from(
      e.currentTarget.querySelectorAll<HTMLButtonElement>('button[data-category]'),
    )
    const i = buttons.indexOf(e.target as HTMLButtonElement)
    if (i < 0) return
    let next = -1
    if (e.key === 'ArrowDown') next = (i + 1) % buttons.length
    else if (e.key === 'ArrowUp') next = (i - 1 + buttons.length) % buttons.length
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = buttons.length - 1
    if (next < 0) return
    e.preventDefault()
    buttons[next].focus()
  }

  const showNav = !isPhone || !detail
  const showPanel = !isPhone || detail
  const summaries = isPhone ? categorySummaries(settings, blockedPlayers.length, t) : null
  const current = CATEGORIES.find(c => c.id === category) ?? CATEGORIES[0]

  const renderCategory = (id: SettingsCategory) => {
    switch (id) {
      case 'appearance':
        return (
          <>
            <Group title={t('settings.groups.theme')}>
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
            </Group>
            <Group title={t('settings.groups.layoutLanguage')}>
              <SelectRow
                label={t('settings.density')}
                description={t('settings.densityDescription')}
                value={settings.density}
                options={[
                  { value: Density.Comfortable, label: t(DENSITY_KEYS.comfortable) },
                  { value: Density.Compact, label: t(DENSITY_KEYS.compact) },
                ]}
                onChange={v => change('density', v as Density)}
                tid='settings-density'
              />
              <SelectRow
                label={t('settings.handCardSize')}
                description={t('settings.handCardSizeDescription')}
                value={settings.hand_card_size}
                options={[
                  { value: HandCardSize.Small, label: t('settings.handCardSizeSmall') },
                  { value: HandCardSize.Medium, label: t('settings.handCardSizeMedium') },
                  { value: HandCardSize.Large, label: t('settings.handCardSizeLarge') },
                ]}
                onChange={v => change('hand_card_size', v as HandCardSize)}
                tid='settings-hand-card-size'
              />
              <SelectRow
                label={t('settings.tableStyle')}
                description={t('settings.tableStyleDescription')}
                value={settings.table_style}
                options={[
                  { value: TableStyle.Material, label: t('settings.tableStyleMaterial') },
                  { value: TableStyle.Felt, label: t('settings.tableStyleFelt') },
                ]}
                onChange={v => change('table_style', v as TableStyle)}
                tid='settings-table-style'
              />
              <SelectRow
                label={t('settings.tablePerspective')}
                description={t('settings.tablePerspectiveDescription')}
                value={settings.table_perspective}
                options={[
                  { value: TablePerspective.Flat, label: t('settings.tablePerspectiveFlat') },
                  { value: TablePerspective.Tilted, label: t('settings.tablePerspectiveTilted') },
                ]}
                onChange={v => change('table_perspective', v as TablePerspective)}
                tid='settings-table-perspective'
              />
              <CursorPicker
                value={settings.cursor_style}
                highContrast={settings.high_contrast}
                onChange={v => change('cursor_style', v)}
              />
              <SelectRow
                label={t('settings.friendsEntry')}
                description={t('settings.friendsEntryDescription')}
                value={settings.friends_entry}
                options={[
                  { value: FriendsEntry.Floating, label: t('settings.friendsEntryFloating') },
                  { value: FriendsEntry.Header, label: t('settings.friendsEntryHeader') },
                ]}
                onChange={v => change('friends_entry', v as FriendsEntry)}
                tid='settings-friends-entry'
              />
              <SelectRow
                label={t('settings.language')}
                description={t('settings.languageDescription')}
                value={settings.language}
                options={LANGUAGE_OPTIONS}
                onChange={v => change('language', v as Language)}
                tid='settings-language'
              />
            </Group>
            <Group title={t('settings.groups.chat')}>
              <SelectRow
                label={t('settings.emojiSkinTone')}
                description={t('settings.emojiSkinToneDescription')}
                value={settings.emoji_skin_tone}
                options={SKIN_TONE_OPTIONS.map(o => ({
                  value: o.tone,
                  label: `${o.swatch} ${t(SKIN_TONE_LABEL_KEYS[o.tone])}`,
                }))}
                onChange={v => change('emoji_skin_tone', v as EmojiSkinTone)}
                tid='settings-emoji-skin-tone'
              />
            </Group>
          </>
        )
      case 'accessibility':
        return (
          <>
            <Group title={t('settings.groups.text')}>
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
                  { value: 'small', label: t(FONT_SIZE_KEYS.small) },
                  { value: 'medium', label: t(FONT_SIZE_KEYS.medium) },
                  { value: 'large', label: t(FONT_SIZE_KEYS.large) },
                ]}
                onChange={v => change('font_size', v as PlayerSettingMap['font_size'])}
                tid='settings-font-size'
              />
            </Group>
            <Group title={t('settings.groups.contrastColor')}>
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
                options={Object.values(ColorVision).map(v => ({
                  value: v,
                  label: t(COLOR_VISION_KEYS[v]),
                }))}
                onChange={v => change('color_vision', v as ColorVision)}
                tid='settings-color-vision'
              />
            </Group>
            <Group title={t('settings.groups.motion')}>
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
                  motionOff
                    ? t('settings.reduceMotionImplied')
                    : t('settings.reduceMotionDescription')
                }
                checked={settings.reduce_motion || motionOff}
                onChange={v => change('reduce_motion', v)}
                disabled={motionOff}
                tid='settings-reduce-motion'
              />
            </Group>
          </>
        )
      case 'gameplay':
        return (
          <Group title={t('settings.groups.duringMatch')}>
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
          </Group>
        )
      case 'keyboard':
        return (
          <>
            <Group title={t('settings.groups.keyboardGeneral')} note={t('settings.keyboard.help')}>
              <ToggleRow
                label={t('settings.singleKeyShortcuts')}
                description={t('settings.singleKeyShortcutsDescription')}
                checked={settings.single_key_shortcuts}
                onChange={v => change('single_key_shortcuts', v)}
                tid='settings-single-key-shortcuts'
              />
            </Group>
            <KeyboardBindings Group={Group} />
          </>
        )
      case 'sound':
        return (
          <>
            <Group title={t('settings.groups.output')}>
              <ToggleRow
                label={t('settings.muteAll')}
                checked={settings.mute_all}
                onChange={v => change('mute_all', v)}
                tid='settings-mute-all'
              />
              <VolumeRow
                label={t('settings.masterVolume')}
                value={settings.volume_master}
                defaultValue={DEFAULT_SETTINGS.volume_master}
                onChange={v => change('volume_master', v)}
              />
            </Group>
            <Group title={t('settings.groups.channels')}>
              <VolumeRow
                label={t('settings.sfxVolume')}
                value={settings.volume_sfx}
                defaultValue={DEFAULT_SETTINGS.volume_sfx}
                onChange={v => change('volume_sfx', v)}
              />
              <VolumeRow
                label={t('settings.uiVolume')}
                value={settings.volume_ui}
                defaultValue={DEFAULT_SETTINGS.volume_ui}
                onChange={v => change('volume_ui', v)}
              />
              <VolumeRow
                label={t('settings.notificationVolume')}
                value={settings.volume_notifications}
                defaultValue={DEFAULT_SETTINGS.volume_notifications}
                onChange={v => change('volume_notifications', v)}
              />
              <VolumeRow
                label={t('settings.musicVolume')}
                value={settings.volume_music}
                defaultValue={DEFAULT_SETTINGS.volume_music}
                onChange={v => change('volume_music', v)}
              />
            </Group>
            <Group title={t('settings.groups.interface')}>
              <SelectRow
                label={t('settings.uiSoundProfile')}
                description={t('settings.uiSoundProfileDescription')}
                value={settings.ui_sound_profile}
                options={[
                  { value: UiSoundProfile.Classic, label: t('settings.uiSoundProfileClassic') },
                  { value: UiSoundProfile.Tabletop, label: t('settings.uiSoundProfileTabletop') },
                  { value: UiSoundProfile.Minimal, label: t('settings.uiSoundProfileMinimal') },
                  { value: UiSoundProfile.Retro, label: t('settings.uiSoundProfileRetro') },
                  { value: UiSoundProfile.Off, label: t('settings.uiSoundProfileOff') },
                ]}
                onChange={v => change('ui_sound_profile', v as UiSoundProfile)}
                tid='settings-ui-sound-profile'
              />
            </Group>
            <Group title={t('settings.groups.music')}>
              <SelectRow
                label={t('settings.lobbyMusic')}
                description={t('settings.lobbyMusicDescription')}
                value={settings.lobby_music}
                options={[
                  ...LOBBY_MUSIC_PROFILES.map(p => ({ value: p.id, label: t(p.labelKey) })),
                  { value: LOBBY_MUSIC_OFF, label: t('settings.lobbyMusicOff') },
                ]}
                onChange={v => change('lobby_music', v as LobbyMusicSetting)}
                tid='settings-lobby-music'
              />
            </Group>
          </>
        )
      case 'notifications':
        return (
          <>
            <Group title={t('settings.groups.notifyAbout')}>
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
            </Group>
            <Group title={t('settings.groups.alerts')}>
              <ToggleRow
                label={t('settings.notifySound')}
                checked={settings.notify_sound}
                onChange={v => change('notify_sound', v)}
                tid='settings-notify-sound'
              />
            </Group>
            <Group title={t('settings.groups.quietHours')}>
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
            </Group>
          </>
        )
      case 'privacy':
        return (
          <>
            <Group title={t('settings.groups.visibility')}>
              <ToggleRow
                label={t('settings.showOnlineStatus')}
                description={t('settings.showOnlineStatusDescription')}
                checked={settings.show_online_status}
                onChange={v => change('show_online_status', v)}
                tid='settings-show-online-status'
              />
            </Group>
            <Group title={t('settings.groups.reach')}>
              <SelectRow
                label={t('settings.allowDms')}
                value={settings.allow_dms}
                options={[
                  { value: 'anyone', label: t(ALLOW_DMS_KEYS.anyone) },
                  { value: 'friends_only', label: t(ALLOW_DMS_KEYS.friends_only) },
                  { value: 'nobody', label: t(ALLOW_DMS_KEYS.nobody) },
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
                    {
                      value: AllowGameInvites.Anyone,
                      label: t('settings.allowGameInvitesAnyone'),
                    },
                    {
                      value: AllowGameInvites.FriendsOnly,
                      label: t('settings.allowGameInvitesFriendsOnly'),
                    },
                  ]}
                  onChange={v => change('allow_game_invites', v as AllowGameInvites)}
                  tid='settings-allow-game-invites'
                />
              )}
            </Group>
            <Group
              title={t('settings.blockedPlayers')}
              note={
                blockedPlayers.length === 0 ? undefined : t('settings.blockedPlayersDescription')
              }
            >
              {blockedError && blockedPlayers.length === 0 ? (
                <div className={styles.emptyBlocked} role='alert'>
                  <p>{t('settings.blockedPlayersError')}</p>
                  <button
                    type='button'
                    className='btn btn-ghost btn-sm'
                    onClick={() => retryBlocked()}
                    {...testId('blocked-players-retry')}
                  >
                    {t('common.tryAgain')}
                  </button>
                </div>
              ) : blockedPlayers.length === 0 ? (
                <p className={styles.emptyBlocked}>{t('settings.noBlockedPlayers')}</p>
              ) : (
                blockedPlayers.map(bp => (
                  <div
                    key={bp.player_id}
                    className={styles.blockedRow}
                    {...testId(`blocked-player-${bp.player_id}`)}
                  >
                    <Avatar playerId={bp.player_id} spec={bp.avatar} size='sm' />
                    <span className={styles.blockedName}>{bp.username}</span>
                    <button
                      type='button'
                      className='btn btn-ghost btn-sm'
                      onClick={() => unblock(bp.player_id)}
                      disabled={unblockPending}
                      {...testId(`unblock-btn-${bp.player_id}`)}
                    >
                      {unblockPending ? '...' : t('settings.unblock')}
                    </button>
                  </div>
                ))
              )}
            </Group>
          </>
        )
    }
  }

  return (
    <div className={styles.root}>
      <header className={styles.header}>
        <h2 id='settings-title' className={styles.title}>
          {t('settings.title')}
        </h2>
        {onClose && (
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onClose}
            aria-label={t('common.close')}
          >
            <Icon name='close' />
          </button>
        )}
      </header>

      <div className={isPhone ? styles.bodyPhone : styles.body}>
        {showNav && (
          <nav
            ref={navRef}
            className={isPhone ? styles.navList : styles.nav}
            aria-label={t('settings.categoriesLabel')}
            onKeyDown={onNavKeyDown}
          >
            {CATEGORIES.map(c => {
              const labelId = `${uid}-${c.id}-label`
              const summaryId = `${uid}-${c.id}-summary`
              return (
                <button
                  type='button'
                  key={c.id}
                  data-category={c.id}
                  className={isPhone ? styles.listItem : styles.category}
                  aria-current={!isPhone && c.id === category ? 'true' : undefined}
                  aria-labelledby={labelId}
                  aria-describedby={summaries ? summaryId : undefined}
                  onClick={() => openCategory(c.id)}
                  {...testId(`settings-category-${c.id}`)}
                >
                  <span className={styles.categoryIcon}>
                    <Icon name={c.icon} size='lg' />
                  </span>
                  <span className={styles.categoryText}>
                    <span id={labelId}>{t(c.labelKey)}</span>
                    {summaries && (
                      <span
                        id={summaryId}
                        className={styles.categorySummary}
                        {...testId(`settings-summary-${c.id}`)}
                      >
                        {summaries[c.id]}
                      </span>
                    )}
                  </span>
                  {isPhone && (
                    <span className={styles.listChevron}>
                      <Icon name='chevron-right' />
                    </span>
                  )}
                </button>
              )
            })}
          </nav>
        )}

        {showPanel && (
          <section
            className={styles.panel}
            aria-labelledby={headingId}
            {...testId('settings-panel')}
          >
            <div className={styles.panelHeader}>
              {isPhone && (
                <button
                  ref={backRef}
                  type='button'
                  className={styles.back}
                  onClick={backToList}
                  {...testId('settings-back')}
                >
                  <Icon name='chevron-left' />
                  {t('settings.back')}
                </button>
              )}
              <h3 id={headingId} className={styles.panelTitle}>
                {t(current.labelKey)}
              </h3>
              <p className={styles.panelDesc}>{t(`settings.categoryDescriptions.${current.id}`)}</p>
            </div>
            {/* Keyed by category so a switch starts at the top of the list. */}
            <div key={current.id} className={styles.panelScroll}>
              {renderCategory(current.id)}
            </div>
          </section>
        )}
      </div>
    </div>
  )
}

// ---------------------------------------------------------------------------
// Group: a small label over a run of rows inside a category
// ---------------------------------------------------------------------------

function Group({
  title,
  note,
  children,
}: {
  title: string
  note?: string
  children: React.ReactNode
}) {
  return (
    <section className={styles.group}>
      <h4 className={styles.groupTitle}>{title}</h4>
      {note && <p className={styles.groupNote}>{note}</p>}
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
  defaultValue,
  onChange,
  disabled,
}: {
  label: string
  value: number
  /** Level to restore on unmute when no earlier level is known (saved as muted). */
  defaultValue: number
  onChange: (v: number) => void
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const muted = value === 0
  // Level to restore on unmute. Seeded from the first non-zero value seen,
  // refreshed when the slider moves or the channel is muted.
  const restoreLevel = useRef(value > 0 ? value : defaultValue)

  return (
    <div className={`${styles.row} ${styles.volumeRow} ${disabled ? styles.rowDisabled : ''}`}>
      <span className={styles.volumeLabel}>{label}</span>
      <div className={styles.volumeControls}>
        <button
          type='button'
          className={`${styles.muteBtn} ${muted ? styles.muteBtnActive : ''}`}
          onClick={() => {
            if (disabled) return
            if (muted) {
              onChange(restoreLevel.current)
            } else {
              restoreLevel.current = value
              onChange(0)
            }
          }}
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
          onChange={e => {
            if (disabled) return
            const next = parseFloat(e.target.value)
            if (next > 0) restoreLevel.current = next
            onChange(next)
          }}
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
// Cursor picker: one preview tile per cursor set
// ---------------------------------------------------------------------------

const CURSOR_LABEL_KEYS: Record<CursorStyle, string> = {
  system: 'settings.cursorStyleSystem',
  clean: 'settings.cursorStyleClean',
  ink: 'settings.cursorStyleInk',
  tabletop: 'settings.cursorStyleTabletop',
}

/** Cursors each tile shows, from public/cursors/<set>/. */
const CURSOR_PREVIEW = ['default', 'pointer', 'text', 'grab'] as const

function CursorPicker({
  value,
  highContrast,
  onChange,
}: {
  value: string
  highContrast: boolean
  onChange: (v: CursorStyle) => void
}) {
  const { t } = useTranslation()
  const labelId = useId()
  return (
    <div className={`${styles.row} ${styles.cursorRow}`}>
      <div className={styles.rowLabel}>
        <span id={labelId}>{t('settings.cursorStyle')}</span>
        <span className={styles.rowDesc}>{t('settings.cursorStyleDescription')}</span>
      </div>
      <fieldset className={styles.cursorPicker} aria-labelledby={labelId}>
        {Object.values(CursorStyle).map(style => (
          <button
            type='button'
            key={style}
            className={`${styles.cursorOption} ${value === style ? styles.cursorOptionActive : ''}`}
            onClick={() => onChange(style)}
            aria-pressed={value === style}
            // The tile's own data-cursor makes the same preferences.css rules
            // that restyle the app show this set's cursors while hovering it.
            // High contrast keeps the system cursors, in the preview too.
            data-cursor={highContrast ? undefined : style}
            {...testId(`settings-cursor-${style}`)}
          >
            <span className={styles.cursorPreview} aria-hidden='true'>
              {style === CursorStyle.System ? (
                <Icon name='system-cursor' size='xl' />
              ) : (
                CURSOR_PREVIEW.map(name => (
                  <img
                    key={name}
                    src={`/cursors/${style}/${name}.png`}
                    srcSet={`/cursors/${style}/${name}.png 1x, /cursors/${style}/${name}@2x.png 2x`}
                    width={32}
                    height={32}
                    alt=''
                  />
                ))
              )}
            </span>
            <span className={styles.cursorName}>{t(CURSOR_LABEL_KEYS[style])}</span>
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
