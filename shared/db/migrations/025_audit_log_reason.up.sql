-- =============================================================================
-- 025_audit_log_reason.up.sql
--
-- Every admin action records why it was taken next to who, on whom and what:
--
--   admin.audit_logs.reason  the admin's stated reason (ban, unban, role
--                            change, report resolution, session force-close);
--                            NULL for actions that take none
--
-- The admin panel filters the trail by actor, target and action, so the
-- target lookup gets an index (the actor already has one).
--
-- Additive: existing rows keep reason NULL.
-- =============================================================================

ALTER TABLE admin.audit_logs ADD COLUMN reason TEXT;

CREATE INDEX idx_audit_logs_target ON admin.audit_logs (target_id, created_at DESC);
