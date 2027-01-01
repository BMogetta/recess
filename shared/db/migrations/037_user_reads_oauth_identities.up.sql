-- =============================================================================
-- 037_user_reads_oauth_identities.up.sql
--
-- Removing an allow-list entry in user-service revokes the refresh token
-- families of the players signed in with that email, in the same
-- transaction. The email of a signed-in player is on oauth_identities, so
-- svc_user reads it there.
--
-- Additive: a grant only, so the running releases are unaffected.
-- =============================================================================

GRANT SELECT ON oauth_identities TO svc_user;
