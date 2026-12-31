-- =============================================================================
-- 034_revoke_game_players_update.up.sql
--
-- game-server's role no longer updates players: user-service owns player
-- rows, and the only game-server UPDATE on the table was a soft delete
-- nothing called. svc_game keeps SELECT and INSERT (player and bot creation).
-- No game-server query locks players rows (SELECT ... FOR UPDATE), which
-- would also need UPDATE.
-- =============================================================================

REVOKE UPDATE ON players FROM svc_game;
