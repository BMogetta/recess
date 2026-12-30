-- =============================================================================
-- 017_admin_aborted_results.up.sql
--
-- An admin force-close now records a result instead of finishing the
-- session silently:
--
--   game_results.ended_by         gains 'admin'
--   game_result_players.outcome   gains 'aborted'
--
-- Every player of a force-closed session gets 'aborted': nobody won or lost,
-- the session is not rated and earns no achievement progress.
--
-- Additive: existing rows keep their values.
-- =============================================================================

ALTER TABLE game_results
    DROP CONSTRAINT game_results_ended_by_check,
    ADD CONSTRAINT game_results_ended_by_check
        CHECK (ended_by IN ('win', 'draw', 'forfeit', 'suspended', 'timeout', 'ready_timeout', 'admin'));

ALTER TABLE game_result_players
    DROP CONSTRAINT game_result_players_outcome_check,
    ADD CONSTRAINT game_result_players_outcome_check
        CHECK (outcome IN ('win', 'loss', 'draw', 'forfeit', 'cooperative', 'aborted'));
