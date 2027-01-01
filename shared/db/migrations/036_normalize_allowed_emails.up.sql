-- =============================================================================
-- 036_normalize_allowed_emails.up.sql
--
-- The GitHub sign-in allow list matches emails case-insensitively and
-- without surrounding spaces: auth-service looks them up and user-service
-- stores and removes them as lower(btrim(email)). This stores the existing
-- rows the same way, so a row typed as "Alice@Example.com " matches the
-- player GitHub reports as alice@example.com.
--
-- Rows that collapse into one address keep a single row, the strongest
-- invite: the highest role, then the latest expiry (no expiry first), then
-- the oldest row. The primary key stays the uniqueness guarantee.
--
-- Safe ahead of the service releases: no table, column or grant changes.
-- The running auth-service compares exactly, so until it is released a
-- GitHub email with capitals still needs an exact row (as before), while a
-- lowercase one now also matches rows that were invited with capitals. The
-- running user-service keeps inserting and deleting the exact text it is
-- given, so invites added in between keep their case until re-added.
-- =============================================================================

DELETE FROM allowed_emails a
USING (
    SELECT email,
           row_number() OVER (
               PARTITION BY lower(btrim(email))
               ORDER BY role DESC, expires_at DESC NULLS FIRST, created_at, email
           ) AS rn
    FROM allowed_emails
) ranked
WHERE a.email = ranked.email
  AND ranked.rn > 1;

UPDATE allowed_emails
SET email = lower(btrim(email))
WHERE email <> lower(btrim(email));
