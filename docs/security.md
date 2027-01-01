# Security

## Authentication

GitHub OAuth via `auth-service`. Tokens are stored in HTTP-only cookies:

- `recess_session` -- access token: EdDSA (Ed25519) JWT with a `kid` header,
  15 min TTL, `Path=/`, `SameSite=Lax`. See "Token keys".
  Its `sid` claim names the refresh token family it belongs to. The shared
  auth middleware refuses a token without `sid`.
- `recess_refresh` -- refresh token: 32 random bytes (base64url), 7 day
  sliding TTL, `Path=/auth/refresh`, `SameSite=Strict`. Only its SHA-256 is
  stored (`refresh_tokens`).

The GitHub authorization code flow uses PKCE with S256 (RFC 7636; GitHub
documents `code_challenge` / `code_verifier` for OAuth Apps and accepts only
S256). `/auth/github` generates the state and a 43-character verifier and
keeps both in the `oauth_state` cookie (HttpOnly, `Path=/auth`, 5 min) with
the time it was issued, under an HMAC keyed by the OAuth state key: the value
cannot be tampered with, and the server refuses one older than 5 min whatever
the browser keeps. The callback checks the signature, the age and the state,
then sends the verifier with the code exchange: an intercepted code is
useless without it.

### Token keys

Only auth-service can mint access tokens. Key material and who holds it:

| Secret | Holder | Use |
|---|---|---|
| `JWT_SIGNING_KEY` | auth-service | Ed25519 private key that signs access tokens. PEM (PKCS#8) or base64 PKCS#8 DER. Not derived from anything, so it rotates on its own. Unset with the OpenBao transit signer, where the key stays in OpenBao ("Signing in OpenBao transit"). |
| `JWT_PUBLIC_KEYS` | every service (auth-service included) | Ed25519 public keys that verify access tokens. PEM or base64 SPKI DER, comma separated. One key normally, two during a rotation. Not secret. |
| `AUTH_KEY_SEED` | auth-service | At least 32 bytes. The refresh key and the OAuth state key are derived from it with HKDF-SHA256, one versioned info label per purpose: `recess/refresh/v1`, `recess/oauth-state/v1` (`services/auth-service/internal/keys`). |

Verification (`sharedmw.TokenVerifier`, used by `Require` and the maintenance
admin exemption) accepts only `alg: EdDSA`: an HS256 token keyed by the public
key, `alg: none` and every other algorithm are refused before any key is
chosen. The token must carry a `kid` naming one of the configured keys; there
is no fallback to trying every key. `exp` and `sid` are required and the
session denylist is checked, as before. The `kid` is the RFC 7638 JWK
thumbprint of the public key, computed from the key itself, so the
configuration only lists keys and a kid can never point at the wrong one.
auth-service refuses to start when its signing key's public half is not in
its own `JWT_PUBLIC_KEYS` (with the transit signer, it never signs with a key
version that is not listed there).

Services read their keys from the environment through `shared/config` at
startup and never fetch them. For tooling, auth-service serves the
verification keys as a JWK Set at `GET /.well-known/jwks.json` on its
internal port: the path is outside the `/auth` prefix Traefik routes, and the
handler answers 404 to anything carrying proxy headers (like
`/auth/bot-login`). `make test-routing` checks it is not public.

`make gen-keys` writes a local keypair and seed into the gitignored `.env`
(it keeps keys already set unless `FORCE=1`). Deployed environments generate
theirs the same way (`openssl genpkey -algorithm ed25519`, `openssl rand -hex
32`) and store them as secrets. Tests generate keys at run time; no private key
is committed.

Moving from the former shared HS256 `JWT_SECRET` to these keys has no
compatibility window: old and new images reject each other's tokens and a
new image exits at startup without its keys. Create the secrets first, roll
all services together, and expect every player to sign in again once.

#### Rotating the signing key

No downtime, no forced sign-out:

1. Generate a new keypair. Set `JWT_PUBLIC_KEYS` to `old,new` on every
   service, auth-service included, and roll them all out. Both keys now
   verify.
2. Set auth-service's `JWT_SIGNING_KEY` to the new private key and roll it
   out. New tokens carry the new `kid`; tokens signed with the old key keep
   verifying.
3. Wait at least the access token TTL (15 min) plus the time the rollout took,
   then set `JWT_PUBLIC_KEYS` to `new` everywhere and roll out. Delete the old
   private key.

Skipping step 1 makes services refuse new tokens until they get the new
public key; auth-service itself refuses to start. After step 3 a token whose
`kid` names no configured key is answered 401 `{"error":"token_expired"}`,
not a bare 401: an idle browser still holding a token of the old key refreshes
(the refresh cookie authenticates that, not the access token) and gets one
signed with the new key instead of being signed out. A token with a known
`kid` and a bad signature stays a bare 401.

For a compromised signing key, do steps 1 to 3 back to back without the wait:
every token signed with the leaked key stops verifying once step 3 is out, and
players refresh into tokens signed with the new key (refresh tokens are not
signed with it). Revoke families as well if the leaked key may have minted
tokens for them: a forged token with a new `sid` is not on any denylist, but
it stops working at step 3.

#### Signing in OpenBao transit

auth-service can sign inside OpenBao's transit engine instead of holding
`JWT_SIGNING_KEY`, so the private key never exists in a pod, a Secret or an
env var. `JWT_SIGNER` picks the signer (`shared/config`, `LoadTokenSigner`):

| Variable | Default | Use |
|---|---|---|
| `JWT_SIGNER` | `local` | `local` signs with `JWT_SIGNING_KEY` in memory. `openbao-transit` signs in OpenBao; `JWT_SIGNING_KEY` must then be unset (auth-service refuses to start otherwise). |
| `OPENBAO_ADDR` | none (required for transit) | OpenBao's base URL, scheme, host and port only (`https://openbao.openbao.svc:8200`). |
| `OPENBAO_TOKEN_FILE` | none (required for transit) | Path of a file holding the OpenBao token. Read before every request, so a token the platform rewrites in a mounted file is used without a restart. The token itself is never in the environment. |
| `OPENBAO_CACERT_FILE` | system roots | PEM bundle that verifies OpenBao's TLS certificate (the internal CA). |
| `OPENBAO_TRANSIT_MOUNT` | `transit` | Mount path of the transit engine. |
| `OPENBAO_TRANSIT_KEY` | `recess-jwt` | Name of the `ed25519` transit key. |
| `OPENBAO_CHECK_INTERVAL` | `30s` | How often the background check reads the transit key (a Go duration) to keep `recess_auth_signer_available` current. |

Tokens are the same as with the local signer: EdDSA, the `kid` is the RFC
7638 thumbprint of the public key, and every service verifies them with
`JWT_PUBLIC_KEYS` as before. Nothing changes for verifiers. auth-service
builds the JWS signing input, sends it to `POST /v1/<mount>/sign/<key>` with
an explicit `key_version` (Ed25519 signs the input itself, no prehash), and
checks the returned signature against that version's public key before it
issues the token.

Which version signs: the newest version OpenBao still signs with (at or above
`min_encryption_version`) whose public key is in auth-service's own
`JWT_PUBLIC_KEYS`. A version created by a rotation in OpenBao is therefore
never used before it is listed, and rotating in OpenBao alone cannot produce
tokens other services refuse. auth-service re-reads the key's public half
(`GET /v1/<mount>/keys/<key>`) at most once a minute when it signs, and
before a sign-in or refresh when its last OpenBao call failed or is more than
10 s old. No lock is held across an OpenBao call.

Runtime dependency: every sign-in (GitHub, bot, test) and every refresh signs
in OpenBao. OpenBao is not a readiness dependency: `/readyz` checks only
Postgres and Valkey, so an OpenBao outage leaves every replica in rotation and
`/auth/me`, `/auth/me/capabilities`, logout and the JWKS keep working. Only
the two routes that sign refuse, with a stable error code:

| Route | Answer while signing fails |
|-------|----------------------------|
| `POST /auth/refresh` | 503 `{"error":"signing_unavailable"}` |
| `POST /auth/bot-login`, `GET /auth/test-login` | 503 `{"error":"signing_unavailable"}` |
| `GET /auth/github/callback` | redirect to `/?error=signing_unavailable` (the browser flow's error convention) |

Token verification in the other services never calls OpenBao or auth-service,
so players with a valid access token keep playing until it expires.
auth-service starts without OpenBao (it logs a warning and answers
`signing_unavailable` until the key can sign).

Before it changes any state, a sign-in or refresh asks the signer whether
OpenBao can sign (the pre-flight check). It trusts an OpenBao call that
succeeded in the last 10 s and otherwise reads the key, and it refuses when
OpenBao is down or sealed, the token cannot read the key, the key is not
`ed25519`, or no version is in `JWT_PUBLIC_KEYS`. A refused sign-in starts no
session family. A refused refresh leaves the refresh token unexchanged and
valid for a retry. OpenBao failing after the check passed (inside the 10 s
window, or a token that can still read the key but no longer sign) still
answers `signing_unavailable` and changes nothing either: refresh signs the
new access token before it rotates the refresh token (see "Refresh token
families"), so the same token works on a retry whenever it comes. A sign-in
that fails to sign leaves an unused family behind that expires on its own.

In the browser, a silent refresh that fails for a transient reason does not
sign the player out (`frontend/src/lib/authRefresh.ts`): 408, 429, any 5xx
(`signing_unavailable`, a rollout, a database error), a network error and the
10 s client timeout are transient; any other failure (401, 403) means the
session is gone. On a transient failure the call that needed the refresh
fails with 503, a toast says sign-in is temporarily unavailable, and the
refresh is retried with capped exponential backoff (5 s doubling to 60 s,
with jitter). A failure the server reports before rotating
(`signing_unavailable`, a 500 from a failed read) leaves the token valid for
any later retry. A lost answer (the client timeout, a network error, a proxy
502/504, or a commit whose error hid that it landed) may hide a rotation that
did happen, and the old token then only works within the 10 s grace window:
the first retry after such a failure comes after 2 s (with jitter), and if
that one is lost too, a later retry can be answered as reuse. The gateway
socket waits for the retries instead of spending its reconnect attempts. A
successful retry toasts that sign-in is back; a refused one sends the player
to `/login`. When the outage hits the first load, the login page explains it
and returns to the app once a retry succeeds. The GitHub callback's
`/?error=signing_unavailable` shows the same message on the login page
(`requireAuth` keeps the known sign-in error codes on its redirect there).

Every other failure of the GitHub callback also redirects to `/?error=<code>`
(never a bare error page), and the login page explains each code in English
and Spanish (`LOGIN_ERROR_CODES` in `frontend/src/lib/authGuards.ts`):
`invalid_state` (missing, expired or mismatched state cookie),
`access_denied` (the player cancelled GitHub's consent screen),
`github_unavailable` (GitHub refused the code or did not answer),
`email_unverified` (no verified primary email on the GitHub account),
`email_not_allowed` (not on the allow list, its own page), `account_banned`,
`internal_error` and `signing_unavailable`.

Monitoring: `recess_auth_token_signings_total{result}` counts every
signature on sign-in and refresh by outcome: `signed`, `failed` (the signer
returned an error) and `unavailable` (the pre-flight check refused). The
alert `AuthTokenSigningFailing` (`infra/prometheus-rules/auth.yml`) fires when
failures continue for 5 minutes. It only sees attempts: with no sign-ins or
refreshes it stays silent.

For an outage without traffic, each replica with the transit signer checks the
key in the background, once at startup and then every `OPENBAO_CHECK_INTERVAL`
(default 30 s), the same check as the pre-flight one, and sets the gauge
`recess_auth_signer_available` to 1 (the key can sign) or 0 (OpenBao down or
sealed, token refused, key not `ed25519`, or no version in
`JWT_PUBLIC_KEYS`). An outage shows within one interval. The alert
`AuthTokenSignerUnavailable` (same file) fires when a replica reports 0 for 3
minutes. auth-service logs the change once (an error when the check starts
failing, an info line when it succeeds again), not on every check. With
`JWT_SIGNER=local` there is no check and no gauge, so the alert cannot fire.

Each OpenBao call has a 5 s timeout, ignores `HTTP_PROXY`, and does not follow
redirects (the token header would follow them). Errors carry the HTTP status
and OpenBao's error text, never the token or the signed data. Use `https` for
`OPENBAO_ADDR` outside local development; auth-service logs a warning at
startup for plain `http`.

Setup (OpenBao CLI, as an operator):

```sh
bao secrets enable transit
bao write -f transit/keys/recess-jwt type=ed25519   # not exportable (the default)
bao policy write auth-service - <<'POLICY'
path "transit/keys/recess-jwt" { capabilities = ["read"] }
path "transit/sign/recess-jwt" { capabilities = ["update"] }
POLICY
```

auth-service's token gets only that policy. How the token reaches
`OPENBAO_TOKEN_FILE` (an OpenBao Agent sidecar, a Kubernetes auth login, a
mounted Secret) belongs to the deployment. `TestTransitSigner_OpenBao`
(`services/auth-service/internal/jwt`) runs this setup and policy against a
real OpenBao.

`JWT_PUBLIC_KEYS` takes SPKI, and transit prints the raw 32-byte key. Prepend
the fixed Ed25519 SPKI header to get the base64 entry for version `N` (run it
on the operator's machine: it needs `jq`, which the OpenBao image lacks; the
octal escapes work in every `printf`):

```sh
N=1
bao read -format=json transit/keys/recess-jwt \
  | jq -r ".data.keys[\"$N\"].public_key" | base64 -d \
  | { printf '\060\052\060\005\006\003\053\145\160\003\041\000'; cat; } | base64
```

Rotating with transit replaces the three steps above; no private key is ever
handled:

1. `bao write -f transit/keys/recess-jwt/rotate`. Nothing changes yet:
   auth-service keeps signing with the old version, which is the newest one
   listed.
2. Add the new version's public key to `JWT_PUBLIC_KEYS` on every service and
   roll them out, auth-service last: it signs with the new version as soon as
   it runs with the new list, and a service still on the old list would answer
   those tokens `token_expired` until its own restart.
3. Wait at least the access token TTL plus the rollout time, remove the old
   public key from `JWT_PUBLIC_KEYS` everywhere and roll out. Then retire the
   old version in OpenBao (`bao write transit/keys/recess-jwt/config
   min_decryption_version=<new> min_encryption_version=<new>`, then
   `bao write -f transit/keys/recess-jwt/trim min_available_version=<new>`).

A leaked OpenBao token is a signing oracle, not a leaked key: revoke the token
(`bao token revoke`), then rotate as above without the wait.

Moving from the local signer: create the transit key, add its public key to
`JWT_PUBLIC_KEYS` everywhere next to the local one, then switch auth-service
to `JWT_SIGNER=openbao-transit` with `JWT_SIGNING_KEY` unset. After the TTL,
drop the local public key from `JWT_PUBLIC_KEYS` and destroy the local private
key.

Trying it locally: `make up-openbao` (after `make gen-keys`) starts the app
stack with auth-service on the transit signer, through the opt-in `openbao`
Compose profile (`docker-compose.openbao.yml`):

1. `openbao-init` (`infra/openbao/init.sh`) initializes and unseals a local
   OpenBao (in-memory storage, plain http on `data_network`, no published
   port, same image digest as the integration tests), enables transit,
   creates `recess-jwt` and the policy above, and writes a token limited to
   it to the `openbao_token` volume, readable only by auth-service's user.
   The init output (unseal key, root token) stays in the `openbao_state`
   volume; the script prints neither.
2. The script's last line is the key's public half in SPKI form. The target
   appends it to `JWT_PUBLIC_KEYS` from `.env` for this run only (`.env` is
   not changed), so every service accepts the tokens, and starts the stack
   with auth-service set to `JWT_SIGNER=openbao-transit` and no
   `JWT_SIGNING_KEY`.

Sign in as usual; the `kid` of the `recess_session` cookie is the transit
key's. `make up` and the other targets keep the local signer. OpenBao keeps
everything in memory, so after the `openbao` container is recreated or
restarted (sign-in and refresh then answer `signing_unavailable`), run
`make up-openbao` again: it sets up a new key and restarts the services with its
public key. `make down` stops these containers too.

#### Rotating a derived key

Bump the purpose's label in `services/auth-service/internal/keys` (for
example `recess/oauth-state/v1` to `v2`) and deploy auth-service. The seed and
the other purpose are untouched.

- OAuth state (`recess/oauth-state/v*`): a sign-in started before the deploy
  (at most 5 min old) fails at the callback with `invalid oauth state`; the
  player clicks sign in again.
- Refresh (`recess/refresh/v*`): stored hashes stay valid, since only the
  next successor is derived with the new key. During the rollout and for
  10 s after it, a refresh that races another one of the same family within
  the grace window can be served by a replica of the other version, derive a
  different successor and be taken for reuse, revoking that family (the
  player signs in again). Keep the rollout short.

Rotating `AUTH_KEY_SEED` itself rotates both purposes at once, with both
effects above. Rotate the seed when it may have leaked; bump a label when only
one purpose needs a new key.

### Refresh token families

Each sign-in (GitHub, bot login, test login) starts a family: one
`player_sessions` row whose ID is the `sid` claim. `POST /auth/refresh`
exchanges the refresh token for a new access token and a new refresh token in
the same family, so `sid` stays the same across rotations, and slides the
family's expiry to 7 days from now. Following the OAuth 2.0 Security BCP
(RFC 9700, section 4.14.2), presenting a refresh token that was already
exchanged revokes the whole family (`revoked_reason = refresh_reuse`): either
the token leaked or it was replayed, and the server cannot tell the thief
from the owner. The only exception is a grace window of 10 s
(`RefreshGraceWindow`): the family's immediately previous token, presented
within 10 s of its rotation while its successor is still unused, gets the
same new refresh token again (with a freshly signed access token). That
covers a request that was in flight when another one rotated the cookie. The
successor token is derived from the presented one with an HMAC keyed by the
refresh key, so no refresh token is ever stored in clear. Concurrent
refreshes of one family are serialized on the family row.

Refresh does everything that can fail for a transient reason before it
rotates: it looks up the token's family, checks the ban, re-reads the player
and signs the new access token, and only then exchanges the refresh token.
The rotation is the last step that can fail, in its own transaction. A
failure before it (signing, a database error) answers 503 or 500, leaves the
cookies alone and the token unexchanged, so a retry with the same token after
any delay succeeds; presenting an exchanged token again after the grace
window is reuse, so rotating first would turn a transient failure into a
revoked family. A rotation whose answer is lost (see the browser retries
above) is covered only by the grace window. Only a missing token, an inactive family, reuse, a ban or a
deleted player answer 401/403 and clear the cookies. `/auth/me` likewise
answers 404 only for a missing player and 500 for a database error.

auth-service prunes hourly (every replica, idempotent): families revoked or
expired more than 7 days ago are deleted with their tokens, and so are
rotated tokens of live families rotated more than 7 days ago. A browser
cannot hold a refresh cookie that old, so reuse detection still covers every
cookie it can present; only a stolen copy older than that is answered as an
unknown token (401) instead of revoking the family.

The frontend runs at most one refresh at a time across all tabs of a browser
(Web Locks, with a BroadcastChannel fallback), so tabs do not race each
other into the reuse check.

### Revocation

A family is revoked on logout, on refresh token reuse, on a ban (every
family of the player), on a role change (every family of the target, in
user-service) and when an allow-list entry is removed (every family of the
players whose GitHub identity has that email, in user-service, reason
`invite_removed`). Revoking writes `session:revoked:{sid}` in Valkey for the access
token lifetime plus 2 min (see `shared/redis-keymap.md`), and the auth middleware of
every service checks it on every request, WebSocket handshakes included: a
revoked family's access tokens stop working at once (401
`{"error":"session_revoked"}`), not when they expire. If Valkey cannot be read
the middleware answers 503 (fail closed): failing open would let a revoked
token through exactly when the denylist cannot be read. This adds no new
failure mode, since Valkey is already a hard dependency of every service
(refresh sessions and their revocation events, the ranked queue, Pub/Sub
fan-out to WebSockets, Asynq timers): without it the platform is down
either way. Revoking also publishes
`player.session.revoked` so ws-gateway closes the family's sockets (see
"WebSocket Gateway").

Logout (`POST /auth/logout`, or `POST /auth/refresh/logout`, which the app
calls) revokes the family named by the access token's `sid` claim and the
family of the refresh cookie (normally the same one). The access token only
needs a valid signature: an expired one still logs out. When it does not
verify at all (its key was rotated out of `JWT_PUBLIC_KEYS`, or the cookie
is gone), the refresh cookie alone finds the family. That cookie is scoped
to `Path=/auth/refresh`, which is why the app posts to
`/auth/refresh/logout`. A request with
neither a verifiable token nor a refresh cookie gets 401 and changes
nothing, so a cross-site post cannot log anyone out (it carries neither the
Lax access cookie nor the Strict refresh cookie). A refresh cookie whose
family is already gone still clears the cookies. A failure to revoke
answers 500 and keeps the cookies; the app then stays signed in and says
the logout failed instead of leaving a usable session behind. Other tabs of
the same browser share the cookies and so the family: they are signed out
too. Other devices are not.

A ban revokes every family of the player, denylists them and disconnects
all their WebSockets (`player.banned` -> auth-service ->
`player.session.revoked` without a session ID). While the ban lasts, GitHub
login, bot login, refresh and the WebSocket handshake all refuse the player.

There is no single-active-session rule: a player can hold any number of
families (devices, browsers) at once.

### Cross-site requests

The session cookie is `SameSite=Lax`, which keeps other sites from sending
it on a write but not sibling subdomains of the app's domain (a Grafana or
Unleash host next to it): those are the same site. So every service also
checks where a state-changing request comes from, with
`sharedmw.SameOrigin` mounted on its main router (`cmd/server/router.go`;
ws-gateway has only GET routes today and checks the handshake `Origin`
itself, see "WebSocket Gateway"):

1. `GET`, `HEAD` and `OPTIONS` pass.
2. `Sec-Fetch-Site: same-origin` or `none` passes.
3. Otherwise the `Origin` header decides: it passes when its host (port
   included) equals the request's `Host`, or when the whole origin is listed
   in `ALLOWED_ORIGINS`. `null` and every other origin get 403
   `{"error":"forbidden"}`.
4. `Sec-Fetch-Site` (`same-site`, `cross-site`) without `Origin` gets 403.
5. A request with neither header passes. Browsers send `Origin` on every
   cross-origin request that is not `GET` or `HEAD`, so only non-browser
   clients lack both (bot-runner, curl, Playwright API request contexts,
   server-to-server tools), and none of them rides a visitor's cookie.

The host comparison ignores the scheme because TLS ends at the proxy, so the
service never sees the scheme the browser used. Local play over a LAN address
works with no configuration, since the page and the API share the host.
`ALLOWED_ORIGINS` (comma separated, parsed by `config.AllowedOrigins`, the
same list ws-gateway checks handshakes against) is optional for these
services; it is only needed when a page on another origin must call the API.
Each service's `router_test.go` sends cross-site writes to its main router
and expects 403, and same-origin writes and expects anything else
(`sharedmw/sameorigintest`). In chat-service, game-server and user-service
the check wraps the API router from outside, so a refusal there has no
trace span; the WARN log line records it.

### Test mode

`TEST_MODE=true` mounts `/auth/test-login` (sign in as any player), the
match-service queue reset and game-server's debug scenarios, and lets
game-server run without `JWT_PUBLIC_KEYS`. Every service calls
`config.MustCheckTestMode` at the start of `main` and exits when `TEST_MODE`
is true and `ENV` is not `development` or `test` (an unset `ENV` is refused
too). Compose sets `ENV=${ENV:-development}` on every service that receives
`TEST_MODE`, so `make up-test` and the E2E workflow keep starting.
`ALLOW_DEBUG_SCENARIOS=true` mounts game-server's debug scenarios on its own,
without this check.

## Roles and Admin Access

`players.role` is an ordered enum: `player < manager < owner`. Bots are
players with `is_bot = true` and sign in with their stored role. The JWT
carries the role at issue time, and a refresh re-reads it from the database.

- user-service admin routes (`/api/v1/admin/*`) accept the JWT role only as a
  first filter: every request re-reads the caller's role from `players` and
  refuses a caller whose current role is too low or whose row is gone or
  soft-deleted. A demotion takes effect on the next request there.
- Elsewhere (game-server `/admin/stats` and session force-close, chat-service
  message hiding, the owner-only DM read, the manager read of another
  player's mute list) the JWT role is trusted. A role change revokes every
  refresh token family of the target and denylists them, so a token with the
  old role stops working on its next request and the player signs in again
  with the new role.

What each role may do to others:

- Role changes are owner-only. Nobody can demote an owner through the API
  (only directly in the database), so owners cannot demote themselves either.
  A bot can only hold the `player` role: bot-runner signs in as the bot and
  would otherwise get an elevated token.
- Bans: the caller's role must be strictly above the target's, owners can
  never be banned and nobody can ban themselves. The ban SQL enforces this
  against the stored roles too.
- Report reviews: a `ban_id` given with a review must be a ban of the
  reported player. The store query checks it (`WHERE id = $1 AND
  player_id = $2`) and the API answers 400 otherwise, so a review cannot
  point at somebody else's ban.
- Allowed emails (the GitHub login allow-list, checked on every login):
  managers can add, rewrite and remove `player` entries only; owners can
  manage any entry. A manager cannot remove an owner's entry and so lock
  them out. Entries are stored trimmed and lowercased (user-service
  normalizes on add and remove, migration 036 normalized the existing
  rows), and auth-service normalizes the GitHub email the same way before
  the lookup, so an invite matches regardless of case and surrounding
  spaces. Removing an entry locks its holder out at once: the same
  transaction revokes the families of the players signed in with that email,
  and user-service denylists them and publishes `player.session.revoked`, so
  the next refresh fails and open sockets close.

### Maintenance mode

With the `maintenance-mode` flag on, every service except auth-service
answers 503 `{"error":"maintenance"}` to mutations (POST, PUT, PATCH,
DELETE); reads, health checks and metrics pass. auth-service does not run
the middleware, so login, refresh and logout keep working and players can
see the maintenance banner.

Managers and owners are exempt only on admin and moderation routes. The
exemption needs a valid session cookie whose role is manager or owner,
verified like `sharedmw.Require` does, and a family that is not on the
session denylist (a denylist that cannot be read means no exemption). The
route's own role checks still run, so user-service re-reads the role from
`players` as usual. Exempt routes:

- user-service: everything under `/api/v1/admin/` (bans and unbans, report
  reviews, broadcasts, role changes, allowed emails)
- game-server: `/api/v1/admin/` and session force-close
  (`DELETE /api/v1/sessions/{id}`)
- chat-service: room message hide
  (`DELETE /api/v1/rooms/{roomID}/messages/{messageID}`)

Gameplay and every other mutation stay blocked for everyone, admins
included.

### Audit trail

`admin.audit_logs`, owned by user-service, is the single audit trail for
admin actions in every service. Each row has the actor, action, target,
reason (where the action takes one), details, time and `service` (where the
action happened). Managers read it at `GET /api/v1/admin/audit-logs`,
filterable by `actor` (player ID), `target` (target ID), `action`,
`service`, `target_type` and time; the admin panel's Audit log tab offers
the actor, target and action filters. Other services send their rows as
`audit:record` Asynq tasks from a transactional outbox (see
`shared/contracts.md`); user-service writes them once per `event_id`.

Every admin write route is declared with `sharedmw.Audited(action)`
(`shared/middleware/audit_route.go`, actions from `shared/audit`). The
handler calls `sharedmw.MarkAuditRecorded` once the record is written;
a request that succeeds without that mark is logged as an unaudited admin
action. Each service has a route test (`TestAdminWriteRoutesAreAudited`)
that walks its router and fails when a write route under `/admin/` or
behind the role gate lacks the declaration, unless an allowlist names it
with the reason.

A reason is required, non-blank and at most 500 characters for a ban, an
unban (`DELETE /api/v1/admin/bans/{banID}`, body `{"reason": "..."}`), a
role change and a session force-close. A report review records its
optional resolution as the reason.

user-service records its own admin actions in the transaction of the action
itself, so neither commits without the other: `ban_issued` (reason, expiry,
ban ID), `ban_lifted` (reason, the player as target, ban ID), `report_reviewed` (resolution, linked
ban), `role_changed` (reason, old and new role), `email_added`,
`email_removed`. `broadcast_sent` changes no row, so its record (message,
type, and `delivery`: `delivered` when Valkey accepted the publish, `failed`
when it did not and the API answered 503) is written after the publish, and
`feedback_status_changed` (new status) after the status update; a failed
write is logged and does not undo the action.

Dead letters (`GET /api/v1/admin/dead-letters`, `POST
/api/v1/admin/dead-letters/replay` and `/discard`, manager or owner): every
replay or discard that reaches the owning service is recorded as
`dead_letter_replayed` or `dead_letter_discarded`, target
`<service>/<kind>/<source>/<id>`, with no reason (the outcome is the record), `outcome` (`ok`, `failed` when a
replayed handler failed again, `replayed_not_deleted` when it succeeded but
the entry is still listed, `not_found`, `invalid`, `unavailable`) and the
owner's error. The API answers failures with a generic message (409, 404,
400 or 502); the error itself is only in the audit row and in the listed
entry. Replays and discards share a per-admin budget of 60 per window
(`AdminActionDeadLetter`). Requests rejected before reaching the owner (unknown service,
missing fields) are not recorded. The owners' `deadletter.v1` gRPC servers
have no authentication of their own, like every internal gRPC server. Each
listens on a port of its own (game-server :9180 and rating-service :9185 next
to their other gRPC ports), so the network policy can let only user-service
reach them.

game-server records a session force-close (`DELETE /api/v1/sessions/{id}`,
body `{"reason": "..."}`, reason required and at most 500 characters) as
`session_force_closed` with the reason, through its task outbox in the same
transaction as the close.

chat-service records a hidden room message
(`DELETE /api/v1/rooms/{roomID}/messages/{messageID}`, scoped to that room)
as `message_hidden`, in the same transaction as the hide, and an owner
reading a conversation they are not part of as `dm_read`. The DM read is
recorded before any message is returned: when the task cannot be written
the read answers 500. Every page writes a task, but pages read within 10
minutes of the first page of that conversation by the same owner fold into
one audit row, whose `last_page_read_at` is the latest page; a page after
the 10 minutes starts a new row.

## WebSocket Gateway

`ws-gateway` authenticates the handshake with the `recess_session` cookie
(never a query token) and checks the `Origin` header against
`ALLOWED_ORIGINS`. When that variable is unset it accepts only same-origin
handshakes (Origin host equal to the request Host), so a page on another site
cannot open a socket that rides the visitor's cookie. Set `ALLOWED_ORIGINS` in
every deployed environment.

Room access (participant, or spectator when the spectator rules below allow
it) is checked when a socket subscribes to a room, and again when the room
publishes `player_joined`, `player_left`, `owner_changed` or a change of
`allow_spectators` or `room_visibility`. A participant socket whose player
left the room, or a spectator socket that no longer passes the spectator
rules, is dropped from the room: a player socket gets a
`room_unsubscribed` event and stays open for its player channel (watching
again means a new `subscribe_room`), a dedicated room socket is closed.

Each socket records the family (`sid`) and the expiry (`exp`) of the access
token it was opened with, and the handshake goes through the shared auth
middleware, so a revoked family cannot open one. Close codes the gateway
sends (`shared/ws`):

| Code | Reason | When | Client |
|------|--------|------|--------|
| 4001 | `token_expired` | the socket's access token reached `exp` | refresh, reconnect |
| 4003 | `session_revoked` | `player.session.revoked`: the socket's family was revoked (logout, refresh token reuse, role change), or the player was banned (every socket) | sign in again |
| 1012 | `service_restart` | the replica is draining on SIGTERM (see below) | reconnect after 250 to 2250 ms, resubscribe |
| 4029 | `rate_limited` | the client kept sending messages over the per-socket rate (see below) | normal backoff, reconnect |

On SIGTERM a replica drains instead of dropping every socket at once: it
fails `/readyz` (check `draining`) and answers new handshakes with 503, then
closes its sockets with 1012, one per slot of `WS_DRAIN_WINDOW_SECONDS`
(default 10) at a random point of the slot, and exits once it holds none
(at most 3 seconds after the window, then up to 10 seconds of HTTP
shutdown). The client reconnects after a random delay without showing
"reconnecting" and without counting it toward its retry limit; a 503 from a
replica still in rotation falls into the normal backoff (with jitter). On
open it resubscribes its room; the game and room pages refetch their state
on `ws_connected` and again on the `room_subscribed` ack, so events sent
while the socket was away are picked up. The Pod's termination grace period
must cover the window plus 20 seconds (30 with the default window, the
Kubernetes default).

A revocation closes only the sockets of that family, so a logout on one
device leaves the player's other devices connected; a ban closes them all.

One player can hold at most 16 sockets per gateway replica
(`hub.MaxConnsPerPlayer`); further handshakes get 429. Inbound frames are
capped at 512 bytes and a client whose 64-message send buffer fills is
disconnected.

Every message a client sends (`subscribe_room`, `unsubscribe_room` or
anything else) takes a token from a per-socket bucket of 20 that refills at
5 per second (`internal/hub/ratelimit.go`), because a subscribe costs a gRPC
access check, a Redis `SUBSCRIBE` and presence publishes. The browser sends
one per room it opens or leaves and one on reconnect, far below that. A
message without a token is dropped
(`recess_ws_control_throttled_total`); after 50 drops without the bucket
refilling completely in between, the socket is closed with 4029
(`recess_ws_control_rate_closed_total`).

### Presence privacy

A player who turns "show online status" off (`show_online_status: false`
in their settings) is shown offline to everyone, with one exception: the
players seated in the same room still see their room presence, because
presence is part of play there.

- `GET /api/v1/presence` reports such a player offline to every viewer but
  themselves.
- Room `presence_update` events about them are published participants-only
  (envelope flag `p`), so spectators never receive them. The snapshot a
  participant gets on joining a room lists only that room's players and
  ignores the setting.
- `GET /api/v1/players/{id}/friend-games` (game-server, owner only) never
  lists such a friend as playing. The friends panel's "Playing" line and
  Watch action come from it.

ws-gateway reads the setting from user-service
(`user.v1.UserService/GetPresenceVisibility`) through a per-replica cache
(5s TTL, at most 10,000 entries), so a change applies within a few seconds.
When the setting cannot be read (RPC error or timeout, or a player missing
from the answer) the player is treated as hidden: failing closed costs a
grey dot, failing open would expose someone who asked not to be seen.
Failed lookups are not cached and are counted in
`recess_ws_presence_visibility_failures_total`. The `presence:{player_id}`
key itself, and the `presence:online` set the admin online count reads, are
written regardless of the setting.

### Watching friends' games

The friends panel lists the live games of the caller's friends from
`GET /api/v1/players/{id}/friend-games`. game-server serves it only to the
player in the path (403 otherwise) and takes the friend list from
user-service (`ListActivityFriends`), which leaves out friends who hide
their online status and friends in a block with the caller. A game carries
a `room_id`, and the panel a Watch action, only when the caller may watch
it: the room allows spectators, is public, is not ranked, seats nobody in a
block with the caller and does not seat the caller. Otherwise the entry
names only the game, so the list never hands out the id of a room the caller
is not meant to watch.

Watch opens the room as an ordinary spectator, so what a spectator receives
is unchanged: ws-gateway still checks the room on subscribe, and game state
is filtered per caller as for any spectator. The public, block and
viewer-seated rules above apply to this list.

### Spectator rules

`game.v1.GameService/IsParticipant` answers `spectators_allowed` for the
caller, and ws-gateway admits a non-participant only when it is true. It is
true only when all of these hold:

- the room's `allow_spectators` setting is `yes`;
- the room is not ranked (`session_mode` setting or active session mode):
  ranked games are never watched while they run;
- no seated player is in a block with the caller, in either direction;
- the room is public, or the caller is a friend of a seated player.
  Invitations are not consulted: a friendship is the only relation that
  opens a private room. A friend who hides their online status does not
  count. The friends panel still offers Watch only for public rooms, so a
  friend reaches a private room only through a link shared with them.

The block and friend checks come from user-service (`ListActivityFriends`)
and are made only for non-participants, so a participant's own socket never
depends on them. `IsParticipant` fails with `Unavailable` (ws-gateway then
refuses the socket with 503) when it cannot reach user-service, and fails
when it cannot read the room's session. ws-gateway re-checks spectator
sockets when `allow_spectators` or `room_visibility` changes and when a
player joins or leaves the room (`player_joined`, `player_left`,
`owner_changed`); a spectator whose re-check fails is dropped like one that
no longer passes.

### Session read routes

game-server's session reads (`GET /api/v1/sessions/{id}`,
`/sessions/{id}/events` and `/sessions/{id}/history`) follow the same rules,
so a live game can be followed over HTTP exactly where it can be watched
over the WebSocket. Both paths call one check (`lobby.Service`
`RoomAccessFor` / `SessionAccessFor`). On the HTTP routes a game is ranked
when the room's `session_mode` setting or the requested session's own mode
says so (instead of the room's active session).

- While the session runs, a player seated in its room reads it with no
  further check (and no user-service lookup). Anyone else needs
  `spectators_allowed` as defined above and gets 403 otherwise. State,
  events and moves are still filtered per caller.
- A finished session is readable by every signed-in player, whatever its
  room's settings or blocks: replays (the replay viewer, opened from the
  game-over screen and from any player's match history) are public.
  `/history` and `/events` then return moves and events unfiltered;
  `GET /sessions/{id}` still filters the state per caller. A game whose
  secrets outlive the game (`engine.FinishedRedactor`, for example which
  crate a Forged Provenance dealer lost) has every finished state and move
  payload of the three routes passed through its redaction, for every
  reader, players included. A game's deal secret (`deal_secret`, the key
  to every shuffle) is removed from every state served, live or finished.
- Lookup errors fail closed: 503 when user-service cannot be read, 500 when
  the room cannot be read from Postgres.

### Room join codes

A private room's join code reaches only its owner and its seated players:
`GET /api/v1/rooms/{id}` returns it to them (`lobby.RoomView.ForViewer`)
and an empty `code` to anyone else. Room lists and the `player_joined`
broadcast, which spectators also receive, never carry a private room's
code (`RoomView.WithoutPrivateCode`). Public room codes are shown to
everyone.

## Ownership Checks (Broken Access Control prevention)

Every endpoint that takes `{playerID}` in the URL **must** verify the caller owns the resource:

```go
callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
if callerID != playerID {
    writeError(w, http.StatusForbidden, "forbidden")
    return
}
```

Rules:
- Apply on every handler where `playerID` identifies a private resource (settings, friends, DMs, unread counts)
- For room-scoped endpoints (`{roomID}`), verify participation via `store.IsRoomParticipant`
- If a resource is intentionally public (profiles, achievements), document it with a comment
- Where managers also need access, allow the caller or `hasMinimumRole(r, sharedmw.RoleManager)` (game-server). `GET /api/v1/players/{id}/sessions` (active sessions) is served only to the player and to managers and owners, and returns sessions without their game state
- Never trust `player_id` from the request body -- always derive from `sharedmw.PlayerIDFromContext` (JWT context)

## Store-Level Authorization

Sensitive SQL queries must scope to the authorized identity:

```sql
-- GOOD: scoped to receiver
WHERE id = $1 AND receiver_id = $2

-- BAD: trusts handler-only check
WHERE id = $1
```

## Injection Prevention

- **SQL**: always parameterized queries (`$1`, `$2`). Never `fmt.Sprintf` for SQL.
- **NUL characters**: Postgres text cannot hold NUL, so a string with one
  would fail the query with a 500. `ValidateBody` refuses a JSON body with
  NUL in any key or string (the `\u0000` escape included) and
  `sharedmw.RejectNUL`, on every main router, refuses one in the URL path or
  query, both with 400 `validation failed`.
- **Redis**: build keys via helper functions (`RoomChannelKey`, `PlayerChannelKey`), never from raw user input.
- **Error responses**: generic messages ("forbidden", "not found"). Never reflect user input or internal details.

## Middleware Stack

All requests go through shared middleware (`shared/middleware/`):

| Middleware | Purpose |
|-----------|---------|
| `auth.go`, `token.go` | JWT verification (EdDSA only, `kid` selects one of `JWT_PUBLIC_KEYS`), session denylist check (`session:revoked:{sid}`, 401 `session_revoked`, 503 when Valkey is unreadable), context injection (PlayerID, Username, Role, session ID, token expiry) |
| `validate.go` | JSON Schema request validation, NUL characters refused first (returns 400 with structured errors) |
| `body_limit.go` | Request size limits via `http.MaxBytesReader` (game-server: 1 MB per request, 16 KiB on the move route, `api.MaxMoveBodyBytes`, answered with 400 by the schema validator) |
| `same_origin.go` | Refuses state-changing requests from another origin with 403 (see "Cross-site requests") |
| `nul.go` | `RejectNUL`: 400 on a NUL character in the URL path or query |
| `recoverer.go` | Panic recovery, logs stack trace, returns generic 500 |

## Profiling endpoints

pprof (`/debug/pprof/*`) has no authentication. It lives only on each
service's internal profiling port (6080 to 6087, `shared/profiling`), never on
the HTTP port Traefik routes to, and Compose does not publish it. It binds
loopback unless `PPROF_ADDR` opens it. Heap and goroutine profiles reveal
code paths and allocation sites, and a CPU profile or trace costs CPU while
it runs, so a deployment that sets `PPROF_ADDR=:<port>` must also add a
NetworkPolicy that lets only the profiler reach that port. `cmdline` is not served. Details and the
checks that guard this: [architecture.md](architecture.md), "Profiling
(pprof)".

## Traefik Security Headers

Defined in `infra/traefik/config/security.yml`:

- Content-Security-Policy (CSP). `script-src 'self'` with no
  `'unsafe-inline'` or `'unsafe-eval'` (index.html loads only files, and zod
  runs jitless so it never probes `new Function`); `connect-src` is the app's
  own origin (API, `/ws`, `/otlp`) plus the sounds host; `object-src 'none'`,
  `base-uri 'self'`, `form-action 'self'`, `frame-ancestors 'none'`.
  `img-src` allows GIPHY's media CDN
  (`media.giphy.com`, `media0` to `media4.giphy.com`, `i.giphy.com`) for chat
  GIFs and nothing else of GIPHY's. `tests/e2e/csp.spec.ts` fails on any
  CSP violation on the login, lobby and game pages.
- HSTS with preload
- X-Frame-Options: DENY
- X-Content-Type-Options: nosniff
- X-XSS-Protection: 0 (the legacy XSS auditor is switched off explicitly; the CSP is the protection). Compose sends it from this file. The cluster has its own copy of the middleware in the recess-deploy repository and sends `1; mode=block` until that copy changes.
- Referrer-Policy: strict-origin-when-cross-origin
- Robots: noindex, nofollow

## Rate Limiting

Layers:
1. **Traefik** -- per-service, per-visitor rate limits (configured via
   labels in docker-compose and `infra/traefik/config/unleash.yml`). Each
   keys on `Cf-Connecting-Ip`, like the cluster's middlewares: behind
   cloudflared every request reaches Traefik from one address, so keying on
   the peer would give all visitors one budget. Cloudflare sets the header
   and replaces a client's value; this relies on only cloudflared reaching
   Traefik in production. Requests without it (local runs) share one budget
   per route. This is the only limit on `/auth/*`. `/auth/bot-login`
   is not routed through Traefik at all: bot-runner calls auth-service
   directly, and auth-service answers 404 to a bot-login request carrying
   proxy headers.
2. **Redis** -- sliding window rate limiter (Lua script) in game-server: 100
   requests per minute per signed-in player, or per client address for
   requests without a valid session (`rl:caller:`, `rl:ip:` in
   `shared/redis-keymap.md`), so players and bots behind one proxy address
   never share a budget. The client address (`shared/clientip`) is
   `Cf-Connecting-Ip` when present (only cloudflared reaches Traefik in
   production), else the rightmost `X-Forwarded-For` entry outside the
   trusted proxy networks (`TRUSTED_PROXY_CIDRS`, default the private ranges
   and loopback), else the peer address. auth-service records the same
   address in each session's device info (`ip_address`), with its own
   `TRUSTED_PROXY_CIDRS`. Moves have a per-player budget (layer 4).
3. **Per-admin budgets** -- a Redis token bucket per actor and action
   (`sharedmw.ActorLimiter`, key `rl:admin:{action}:{actor_id}`), mounted
   after the role check so a refused non-admin spends nothing. Past the
   budget the action answers 429 `rate_limited` with `Retry-After` and
   `recess_admin_action_rate_limited_total{service,action}` grows (alert
   `AdminActionRateLimited` in `infra/prometheus-rules/admin.yml`). A Redis
   error lets the request through: the role check already gates these
   routes. A token comes back (capped at the budget) only when the handler
   explicitly marks the request refundable (`sharedmw.MarkRefundable`) and
   then answers 5xx or panics before a success answer. Handlers mark only
   failures that happen before any side effect; the status code alone never
   refunds, and a 4xx always spends the token. Marked paths today: a ban or
   unban whose target role cannot be loaded, a force-close whose room
   players cannot be loaded or whose audit task cannot be built, and a
   message hide whose audit task cannot be built. Everything else spends the
   token on failure, because the outcome may be a side effect: a failed
   broadcast is audited (`delivery: failed`) and its publish may have gone
   out, and a failed ban, unban, role change, force-close or hide
   transaction may have committed. Hourly defaults, each overridable with
   `ADMIN_RATE_LIMIT_<ACTION>_PER_HOUR` (0 disables it):

   | Action | Route | Default per hour |
   |---|---|---|
   | `ban` | user-service `POST /api/v1/admin/players/{id}/ban` | 30 |
   | `unban` | user-service `DELETE /api/v1/admin/bans/{id}` | 30 |
   | `role_change` | user-service `PUT /api/v1/admin/players/{id}/role` | 10 |
   | `broadcast` | user-service `POST /api/v1/admin/broadcast` | 5 |
   | `force_close` | game-server `DELETE /api/v1/sessions/{id}` | 20 |
   | `message_hide` | chat-service `DELETE /api/v1/rooms/{roomID}/messages/{messageID}` | 60 |
   | `report_review` | user-service `PUT /api/v1/admin/reports/{id}/review` | 120 |
   | `allowed_email` | user-service `POST /api/v1/admin/allowed-emails`, `DELETE /api/v1/admin/allowed-emails/{email}` | 30 |
   | `feedback_review` | user-service `PUT /api/v1/admin/feedback/{id}/status` | 120 |
4. **Per-player write budgets** -- the same token bucket, player-scoped
   (`sharedmw.PlayerRateLimit`, key `rl:player:{action}:{player_id}`),
   keyed by the authenticated caller and mounted before request
   validation, so malformed requests spend tokens too. Past the budget the
   write answers 429 `rate_limited` with `Retry-After` (seconds until the
   next token) and `recess_player_action_rate_limited_total{service,action}`
   grows (no alert: a budget that is too low shows up there and in the
   `player action rate limited` warning log). The frontend shows a toast
   for this answer and stays on the page; only the proxy's per-IP 429 goes
   to `/rate-limited`. Refund and Redis-error behaviour match the admin budgets (a Redis
   error lets the write through). Routes that share an action share one
   budget; `report` is shared across user-service and chat-service. Each
   limit is overridable with `PLAYER_RATE_LIMIT_<ACTION>` (writes per the
   default window, 0 disables it), and `PLAYER_RATE_LIMITS=off` disables
   them all (`make up-test` sets it, since the e2e specs reuse a small
   player pool):

   | Action | Routes | Default |
   |---|---|---|
   | `friend_request` | user-service `POST /api/v1/players/{id}/friends/{targetID}` | 20 per hour |
   | `friendship` | user-service accept, decline and remove friend | 60 per hour |
   | `block` | user-service `POST` and `DELETE /api/v1/players/{id}/block/{targetID}` | 30 per hour |
   | `mute` | user-service `POST /api/v1/players/{id}/mute`, `DELETE .../mute/{mutedID}` | 30 per hour |
   | `profile` | user-service `PUT` profile and avatar | 60 per hour |
   | `settings` | user-service `PUT /api/v1/players/{id}/settings` | 300 per hour |
   | `report` | user-service `POST /api/v1/players/{id}/report`; chat-service room message and DM reports | 10 per hour |
   | `room_message` | chat-service `POST /api/v1/rooms/{roomID}/messages` | 30 per minute |
   | `dm` | chat-service `POST /api/v1/players/{id}/dm` | 20 per minute |
   | `dm_read` | chat-service `POST /api/v1/dm/{messageID}/read` and `POST /api/v1/players/{id}/dm/{otherId}/read` | 300 per minute |
   | `room_create` | game-server `POST /api/v1/rooms` | 10 per 10 minutes |
   | `room` | game-server join, leave, start, add and remove bot | 60 per minute |
   | `room_settings` | game-server `PUT /api/v1/rooms/{roomID}/settings/{key}` | 120 per minute |
   | `session` | game-server ready, surrender, rematch, pause and resume | 60 per minute |
   | `move` | game-server `POST /api/v1/sessions/{id}/move` | 60 per minute |
   | `reaction` | game-server `POST /api/v1/sessions/{id}/reactions` (quick reactions) | 20 per minute |
   | `queue` | match-service join and leave queue | 30 per minute |
   | `match_response` | match-service accept and decline match | 30 per minute |
   | `notification` | notification-service mark read, accept and decline | 120 per minute |
   | `gif_search` | chat-service `GET /api/v1/dm/gifs` (a read, limited because uncached pages spend the app-wide GIPHY budget, see "GIF search (GIPHY)") | 15 per hour |

   Every service with an HTTP write API (all but ws-gateway) has a
   `TestWriteRoutesAreRateLimited` test that walks its
   router and fails when a POST, PUT, PATCH or DELETE route carries neither
   a player nor an admin limit. Routes without one are listed in that test
   with the reason:

   | Route | Why no per-caller limit |
   |---|---|
   | auth-service `POST /auth/refresh`, `POST /auth/logout`, `POST /auth/refresh/logout` | No authenticated caller in context; Traefik's per-IP auth limit applies |
   | auth-service `POST /auth/bot-login` | Internal only, gated by the bot service secret |
   | game-server `POST .../debug/load-state`, `.../debug/load-scenario` | Mounted only with `TEST_MODE` or `ALLOW_DEBUG_SCENARIOS` |
   | match-service `DELETE /api/v1/queue/players/{id}/state` | Test-only reset, 404 unless `TEST_MODE=true` |
   | user-service `POST /api/v1/players/{id}/feedback` | Has its own budget (layer 5 below) with a `feedback_rate_limited` answer the form shows inline |

5. **Player feedback** -- `POST /api/v1/players/{id}/feedback` (user-service)
   spends one token of a per-player bucket on the same script (key
   `rl:admin:feedback:{player_id}`), 5 per hour, before schema validation so
   malformed bodies count too. Past it the route answers 429
   `feedback_rate_limited` with `Retry-After`, which the form shows inline;
   it feeds no admin metric or alert. A Redis error lets the request through.

See [api/routing.md](api/routing.md) for per-service rate limit values.

## GIF search (GIPHY)

Room chat and DMs can send GIFs found through GIPHY. chat-service calls
GIPHY's REST API (`/v1/gifs/search`, `/v1/gifs/trending`) with
`GIPHY_API_KEY`; the browser only calls `GET /api/v1/dm/gifs` and loads the
media from GIPHY's CDN.

- **Key.** Only in chat-service's configuration (`.env` locally, a cluster
  secret in k8s). It is never sent to the browser and never logged: errors
  from the HTTP client drop the request URL (which carries the key), and
  upstream response bodies are neither logged nor returned. An empty key
  turns the feature off (503 `gif_search_disabled`, and
  `GET /api/v1/dm/gifs/config` answers `enabled: false` so the client hides
  the GIF button). The `chat-gifs-enabled` Unleash flag turns it off too.
- **Rating.** Every request asks for `rating=pg` (G and PG content only).
  A message can only carry a GIF that a search served (`gif:item:{id}` in
  Valkey): the server stores its own copy of that GIF's URLs, never URLs from
  the client, and keeps only GIFs whose media sit on the CSP's GIPHY hosts.
- **Budget.** A beta key allows 100 calls per hour for the whole app. A
  Redis sliding window (`gif:budget`) lets at most `GIPHY_HOURLY_BUDGET`
  (90) calls into any hour across every replica; past it the search answers
  429 `gif_search_busy` with `Retry-After`, shown as "GIF search is busy".
  The per-player `gif_search` budget (above) keeps one player from spending
  it for everyone. Results pages are cached for `GIPHY_CACHE_TTL_SECONDS`
  (1h), so repeated searches cost nothing.
- **No rehosting.** Messages store the GIF's id, title and GIPHY URLs
  (`gif` JSONB on `room_messages` and `direct_messages`), never the file.
  Reports and hiding cover GIF messages like text ones.

Privacy:

- **Search terms reach GIPHY.** chat-service forwards the normalized query
  (lowercased, at most 50 characters) and the app language to GIPHY. GIPHY
  sees chat-service's address, not the player's, and no player id: the
  requests carry no `customer_id` or `random_id`. chat-service does not log
  queries, and cache keys hold a hash of the query, not the text; the
  cached results page itself is kept for the cache TTL. The search is a
  `GET` with the query in `q`, so the proxy's access log (Traefik, JSON)
  and HTTP traces record it with the request URL for their retention.
- **Image loads reach GIPHY.** Showing a GIF, in the picker or in a
  message, makes the player's browser fetch it from GIPHY's CDN, so GIPHY
  sees that player's IP address and user agent. GIF images are loaded with
  `referrerPolicy="no-referrer"`, so no referrer is sent. Every player who sees a GIF message makes that request, not only
  the sender. Under reduce motion the still frame loads first and the
  animation only on hover or tap.
- **Analytics.** GIPHY's API returns per-GIF pingback URLs (`onload`,
  `onclick`, `onsent`) that it recommends calling. Recess does not call
  them, so GIPHY gets no per-player interaction events from us.

Terms (checked on the GIPHY developer docs when the feature shipped): the
"Powered by GIPHY" attribution must be shown wherever GIPHY content is
searched (the picker shows it), returned URLs must not be modified, and
content must not be rehosted. The docs also ask integrators not to cache
API responses and to call search from the client; this integration keeps
the key server-side and caches results pages to fit the beta key's hourly
cap. Review both points with GIPHY when applying for a production key.
