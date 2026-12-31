-- =============================================================================
-- 035_game_results_loser.up.sql
--
-- A game can end with one loser and no single winner (Bureaucracy): every
-- other player still in the game wins. game_results.loser_id names that
-- player so a finished session read back (a reload, the replay) shows the
-- same result as the live end. NULL for every other result.
--
-- Additive: a nullable column, so the running game-server keeps inserting
-- without it. svc_game already has SELECT and INSERT on the table.
-- =============================================================================

ALTER TABLE game_results
    ADD COLUMN loser_id UUID REFERENCES players(id);
