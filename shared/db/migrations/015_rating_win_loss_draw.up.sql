-- =============================================================================
-- 015_rating_win_loss_draw.up.sql
--
-- Per-game win, loss and draw counts for each rated player, shown on the
-- leaderboard. rating-service updates them in the same transaction as the
-- MMR when it applies a ranked session: a win counts as a win, a draw as a
-- draw, and a loss or forfeit as a loss. Cooperative sessions are never
-- rated, so they never count.
--
-- Additive: existing rows start at 0 (no backfill from rating_history).
-- =============================================================================

ALTER TABLE ratings.ratings
    ADD COLUMN wins   INT NOT NULL DEFAULT 0,
    ADD COLUMN losses INT NOT NULL DEFAULT 0,
    ADD COLUMN draws  INT NOT NULL DEFAULT 0;
