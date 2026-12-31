-- =============================================================================
-- 027_message_gifs.up.sql
--
-- GIF messages (chat-service, GIPHY search). A message holds either text in
-- content or a GIF in gif, never the file: the provider's terms forbid
-- rehosting, so gif keeps only the GIPHY id, the title and the media URLs on
-- GIPHY's CDN, exactly as the search API returned them. content is '' for a
-- GIF message.
--
-- Additive: nullable columns, existing rows keep NULL.
-- =============================================================================

ALTER TABLE room_messages ADD COLUMN IF NOT EXISTS gif JSONB;
ALTER TABLE direct_messages ADD COLUMN IF NOT EXISTS gif JSONB;
