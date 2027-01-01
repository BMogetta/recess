-- =============================================================================
-- 039_game_renumbers_seats.up.sql
--
-- game-server renumbers a room's seats 0..n-1 when a rematch frees the seats
-- of players who withdrew from the last game, so the seat numbers the room
-- view, the fixed first mover setting, results and events use match the
-- engine's player order.
-- svc_game may update only the seat column.
--
-- Additive: a grant only, so the running releases are unaffected.
-- =============================================================================

GRANT UPDATE (seat) ON room_players TO svc_game;
