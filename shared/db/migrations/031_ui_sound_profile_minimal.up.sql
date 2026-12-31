-- =============================================================================
-- 031_ui_sound_profile_minimal.up.sql
--
-- The "quiet" UI sound profile is renamed "minimal" (and "retro" is added).
-- player_settings.settings is JSONB written by user-service; rewrite the
-- stored value so every row holds a value the settings schema accepts.
-- user-service also reads a leftover "quiet" as "minimal", which covers rows
-- an older user-service writes while the rollout is in progress.
--
-- Data only: no table or column changes.
-- =============================================================================

UPDATE player_settings
SET settings = jsonb_set(settings, '{ui_sound_profile}', '"minimal"')
WHERE settings->>'ui_sound_profile' = 'quiet';
