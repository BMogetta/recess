-- =============================================================================
-- 020_profile_identity.up.sql
--
-- Profile identity fields and the avatar spec (user-service).
--
--   display_name   shown instead of the username when set
--   pronouns       optional free text
--   favorite_game  a registered game id (enum in defs/game_id.json)
--   title          key of an achievement the player has unlocked; the
--                  user-service upsert checks users.player_achievements
--   banner_color   a theme palette token name (defs/banner_color.json)
--   avatar         versioned spec (defs/avatar_spec.json), never an image.
--                  NULL means "use the default generated from the player
--                  id", which the API returns in its place
--
-- Lengths match the JSON Schemas, so a write that skips the schema
-- middleware still cannot store a longer value. Enums stay in the schemas
-- and the handlers, not in CHECKs, so adding a game or palette token needs
-- no migration.
--
-- Additive: new nullable columns plus length checks. Alpha data is
-- disposable; a bio longer than 160 characters is cut to fit.
-- =============================================================================

UPDATE users.player_profiles SET bio = LEFT(bio, 160) WHERE char_length(bio) > 160;

ALTER TABLE users.player_profiles
    ADD COLUMN display_name  TEXT,
    ADD COLUMN pronouns      TEXT,
    ADD COLUMN favorite_game TEXT,
    ADD COLUMN title         TEXT,
    ADD COLUMN banner_color  TEXT,
    ADD COLUMN avatar        JSONB,
    ADD CONSTRAINT player_profiles_display_name_len CHECK (char_length(display_name) BETWEEN 1 AND 32),
    ADD CONSTRAINT player_profiles_pronouns_len     CHECK (char_length(pronouns) BETWEEN 1 AND 24),
    ADD CONSTRAINT player_profiles_bio_len          CHECK (char_length(bio) <= 160),
    ADD CONSTRAINT player_profiles_title_len        CHECK (char_length(title) BETWEEN 1 AND 64),
    ADD CONSTRAINT player_profiles_avatar_object    CHECK (avatar IS NULL OR jsonb_typeof(avatar) = 'object');
