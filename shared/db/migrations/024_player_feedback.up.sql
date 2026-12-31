-- =============================================================================
-- 024_player_feedback.up.sql
--
-- In-app feedback and bug reports (user-service). A player sends a category,
-- a description, the app version and the route template of the page they
-- were on ("/profile/$playerId", never the concrete path), plus an optional
-- screenshot; admins triage them as new, seen or closed. The only identifier
-- stored is the sender's player id (what the player writes or captures is
-- their own choice).
--
-- The screenshot is stored inline (bytea, at most 1 MiB, PNG, JPEG or
-- WebP): the volume is a few small images per player per hour, bounded by
-- the rate limit, and keeping it in the row avoids a second store. The size
-- and type checks here back the ones in the handler.
-- =============================================================================

CREATE TABLE users.feedback (
    id              UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    player_id       UUID         NOT NULL REFERENCES public.players(id) ON DELETE CASCADE,
    category        TEXT         NOT NULL CHECK (category IN ('bug', 'suggestion', 'other')),
    description     TEXT         NOT NULL CHECK (char_length(description) BETWEEN 1 AND 2000),
    app_version     TEXT         NOT NULL CHECK (char_length(app_version) BETWEEN 1 AND 64),
    route           TEXT         NOT NULL CHECK (char_length(route) BETWEEN 1 AND 200),
    screenshot      BYTEA        CHECK (octet_length(screenshot) BETWEEN 1 AND 1048576),
    screenshot_type TEXT         CHECK (screenshot_type IN ('image/png', 'image/jpeg', 'image/webp')),
    status          TEXT         NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'seen', 'closed')),
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CHECK ((screenshot IS NULL) = (screenshot_type IS NULL))
);

-- The admin list filters by status, newest first.
CREATE INDEX idx_feedback_status_created ON users.feedback (status, created_at DESC);
