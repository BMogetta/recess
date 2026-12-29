-- =============================================================================
-- 010_event_outbox.up.sql
--
-- Transactional outbox for async events published by game-server. A row is
-- inserted in the same transaction that finishes a session, then relayed to
-- the Redis Stream named in `stream` and marked published. A Redis outage or
-- a crash between commit and XADD therefore delays the event instead of
-- losing it. Delivery is at least once; consumers dedupe on event_id or on
-- their own natural keys.
--
-- Additive only: no existing table changes.
-- =============================================================================

CREATE TABLE event_outbox (
    event_id     UUID         PRIMARY KEY,
    stream       TEXT         NOT NULL,
    payload      JSONB        NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    attempts     INT          NOT NULL DEFAULT 0,
    last_error   TEXT
);

CREATE INDEX event_outbox_pending_idx
    ON event_outbox (created_at)
    WHERE published_at IS NULL;
