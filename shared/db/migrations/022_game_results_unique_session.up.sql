-- =============================================================================
-- 022_game_results_unique_session.up.sql
--
-- One game_results row per session. Finishing a session once is enforced in
-- code (FinishSession); this backs it in the database.
--
-- Rows written before the constraint may hold duplicates for a session. The
-- earliest result is kept: rating history rows that point at a duplicate are
-- moved to it, then the duplicates are deleted (their game_result_players
-- rows cascade). Plain statements, no temp table or explicit BEGIN:
-- golang-migrate runs the file as one implicit transaction, and the compose
-- initdb runs it on an empty database.
-- =============================================================================

UPDATE ratings.rating_history h
SET result_id = d.keep_id
FROM (
    SELECT id,
           first_value(id) OVER (PARTITION BY session_id ORDER BY created_at, id) AS keep_id
    FROM public.game_results
) d
WHERE h.result_id = d.id
  AND d.id <> d.keep_id;

DELETE FROM public.game_results gr
USING (
    SELECT id,
           first_value(id) OVER (PARTITION BY session_id ORDER BY created_at, id) AS keep_id
    FROM public.game_results
) d
WHERE gr.id = d.id
  AND d.id <> d.keep_id;

ALTER TABLE public.game_results
    ADD CONSTRAINT game_results_session_id_key UNIQUE (session_id);
