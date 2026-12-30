-- =============================================================================
-- 018_audit_trail.up.sql
--
-- One audit trail for every admin action, owned by user-service.
--
--   admin.audit_logs.service   the service where the action happened
--                              ('user-service', 'game-server', 'chat-service')
--   admin.audit_logs.event_id  idempotency key of an audit:record task; NULL
--                              for rows user-service writes itself
--
--   task_outbox                transactional outbox for Asynq tasks written by
--                              game-server and chat-service (shared/taskoutbox).
--                              A row commits with the action it announces and
--                              is relayed to the named queue; each relay only
--                              claims its own producer's rows.
--
-- Additive: existing audit rows get service 'user-service'.
-- =============================================================================

ALTER TABLE admin.audit_logs
    ADD COLUMN service  TEXT NOT NULL DEFAULT 'user-service',
    ADD COLUMN event_id UUID UNIQUE;

CREATE INDEX idx_audit_logs_service ON admin.audit_logs (service, created_at DESC);

CREATE TABLE task_outbox (
    event_id     UUID         PRIMARY KEY,
    producer     TEXT         NOT NULL,
    task_type    TEXT         NOT NULL,
    queue        TEXT         NOT NULL,
    payload      JSONB        NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    attempts     INT          NOT NULL DEFAULT 0,
    last_error   TEXT
);

CREATE INDEX task_outbox_pending_idx
    ON task_outbox (producer, created_at)
    WHERE published_at IS NULL;
