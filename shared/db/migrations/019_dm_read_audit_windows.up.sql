-- =============================================================================
-- 019_dm_read_audit_windows.up.sql
--
-- One dm_read audit row per owner conversation access instead of one per page.
--
--   admin.audit_logs.last_page_read_at  latest page read in the access that
--                                       the row records; NULL when only one
--                                       page was read (dm_read rows only)
--
--   dm_read_audit_windows               chat-service: the open access window
--                                       per (owner, conversation). record_id
--                                       is the audit:record event_id every
--                                       page in the window carries, so
--                                       user-service folds them into one row.
--                                       A page read 10 minutes or more after
--                                       started_at opens a new window.
--
-- Additive: a new nullable column and a new table.
-- =============================================================================

ALTER TABLE admin.audit_logs
    ADD COLUMN last_page_read_at TIMESTAMPTZ;

CREATE TABLE dm_read_audit_windows (
    actor_id     UUID         NOT NULL,
    conversation TEXT         NOT NULL,
    record_id    UUID         NOT NULL,
    started_at   TIMESTAMPTZ  NOT NULL,
    PRIMARY KEY (actor_id, conversation)
);
