import { useTranslation } from 'react-i18next'
import { useGameSetting } from '@/hooks/useGameSetting'
import {
  GAME_SETTINGS,
  GAME_SETTINGS_GAME_IDS,
  type GameSettingKey,
  type GameSettingsGameId,
  gameSettingDef,
} from '@/lib/gameSettings'
import styles from '../Settings.module.css'
import { ToggleRow } from '../ToggleRow'

function GameSettingRow<G extends GameSettingsGameId>({
  gameId,
  settingKey,
}: {
  gameId: G
  settingKey: GameSettingKey<G>
}) {
  const { t } = useTranslation()
  const [value, setValue] = useGameSetting(gameId, settingKey)
  const def = gameSettingDef(gameId, settingKey)
  return (
    <ToggleRow
      label={t(def.labelKey)}
      description={t(def.descriptionKey)}
      checked={value}
      onChange={setValue}
      tid={`game-setting-${gameId}-${settingKey}`}
    />
  )
}

/** The rows of one game's settings, one per registered setting. */
export function GameSettingsRows({ gameId }: { gameId: GameSettingsGameId }) {
  const keys = Object.keys(GAME_SETTINGS[gameId]) as GameSettingKey<GameSettingsGameId>[]
  return (
    <div className={styles.rows}>
      {keys.map(key => (
        <GameSettingRow key={key} gameId={gameId} settingKey={key} />
      ))}
    </div>
  )
}

/** A titled group per game that has settings: the Settings "Games" category. */
export function GameSettingsGroups() {
  const { t } = useTranslation()
  return (
    <>
      {GAME_SETTINGS_GAME_IDS.map(gameId => (
        <section key={gameId} className={styles.group}>
          <h4 className={styles.groupTitle}>
            {t(`lobby.gameNames.${gameId}`, { defaultValue: gameId })}
          </h4>
          <GameSettingsRows gameId={gameId} />
        </section>
      ))}
    </>
  )
}
