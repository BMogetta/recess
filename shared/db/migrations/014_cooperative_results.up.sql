-- =============================================================================
-- 014_cooperative_results.up.sql
--
-- Cooperative games: every player is on one team against the game, so a
-- session ends with a shared team result instead of a winner.
--
--   game_results.team_outcome    'victory' | 'defeat' | 'completed'
--   game_results.team_score      the team's score
--   game_results.team_max_score  the best score the game allows
--
-- The three columns are NULL for competitive games and all set for
-- cooperative ones. Each player of a cooperative game gets the new
-- 'cooperative' outcome (or 'forfeit' for one who surrendered): they did not
-- win or lose on their own, so wins, losses and draws do not count them.
--
-- Additive: existing rows keep NULL team columns and their outcomes.
-- =============================================================================

ALTER TABLE game_results
    ADD COLUMN team_outcome   TEXT CHECK (team_outcome IN ('victory', 'defeat', 'completed')),
    ADD COLUMN team_score     INT,
    ADD COLUMN team_max_score INT,
    ADD CONSTRAINT game_results_team_columns_check CHECK (
        (team_outcome IS NULL AND team_score IS NULL AND team_max_score IS NULL)
        OR (team_outcome IS NOT NULL AND team_score IS NOT NULL AND team_max_score IS NOT NULL)
    );

ALTER TABLE game_result_players
    DROP CONSTRAINT game_result_players_outcome_check,
    ADD CONSTRAINT game_result_players_outcome_check
        CHECK (outcome IN ('win', 'loss', 'draw', 'forfeit', 'cooperative'));
