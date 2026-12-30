-- =============================================================================
-- 013_user_task_outbox.up.sql
--
-- Transactional outbox for Asynq tasks enqueued by user-service. A row is
-- inserted in the same transaction as the state change it announces (today:
-- achievement unlocks), then relayed to the named Asynq queue and marked
-- published. An enqueue failure or a crash between commit and enqueue delays
-- the task instead of losing it. The relay enqueues with the event_id as the
-- Asynq task ID, and consumers dedupe on event_id, so a replay is harmless.
--
-- Additive only: no existing table changes.
-- =============================================================================

CREATE TABLE users.task_outbox (
    event_id     UUID         PRIMARY KEY,
    task_type    TEXT         NOT NULL,
    queue        TEXT         NOT NULL,
    payload      JSONB        NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    attempts     INT          NOT NULL DEFAULT 0,
    last_error   TEXT
);

CREATE INDEX task_outbox_pending_idx
    ON users.task_outbox (created_at)
    WHERE published_at IS NULL;
