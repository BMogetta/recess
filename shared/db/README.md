# shared/db

SQL migrations (`migrations/`), seeds (`seeds/`) and the `recess-db-migrate`
image that applies them in the cluster. How each environment applies the
chain: `docs/architecture.md`, "Database". `make check-migrations` applies it
both ways and compares the results.

## Applying new migrations locally

The compose init path runs the migrations only on an empty volume. On a
running local database, `make migrate` applies the ones it does not have yet
with the migrator image (`scripts/migrate-local.sh`), keeping the data; use
`make reset` only when the init scripts themselves changed or the schema
cannot be placed. `migrations/997_record_migrations.sh` records the version the
init path reached in `schema_migrations`; a volume created before it gets its
version found by comparing schemas, once. Details: `docs/infrastructure/docker.md`,
"Database Initialization".

## Roles

Every object belongs to the role that runs the migrations, and nothing else
uses that role. Each service that talks to Postgres has a group role
(`NOLOGIN`) with grants on the tables its queries use, and nothing more.
Services connect as a login role that is a member of their group role and
owns nothing. `migrations/030_service_roles.up.sql` creates the group roles
and their first grants.

| Group role | Service | Schemas |
|---|---|---|
| `svc_game` | game-server | `public` |
| `svc_auth` | auth-service | `public`, `users` |
| `svc_user` | user-service | `public`, `users`, `admin` |
| `svc_chat` | chat-service | `public` |
| `svc_rating` | rating-service | `public`, `ratings` |
| `svc_notification` | notification-service | `public` |

`public.task_outbox` is the one table two services write: game-server and
chat-service both relay Asynq tasks from it, each claiming only the rows of
its own `producer`. The grant cannot tell the rows apart, so either role can
reach the other's.

match-service and ws-gateway have no database access. bot-runner's dev-only
username lookup reads `players` with game-server's role.

Where the roles come from in each environment:

| | Migrations owner | Service login roles |
|---|---|---|
| docker-compose | the `postgres` superuser (it runs the initdb scripts) | `game_server`, `auth_service`, `user_service`, `chat_service`, `rating_service`, `notification_service`, created by `migrations/998_grant_permissions.sh` |
| cluster | the database owner the migrations Job logs in as; it needs `CREATEROLE` unless the group roles already exist | issued per service by the secrets manager, each `GRANT svc_<name> TO <login>` |
| tests | the testcontainers superuser | `testutil.NewServiceDSN`, one per test |

Credentials can rotate while a service runs: point `DATABASE_URL_FILE` at
the mounted Secret and each new connection reads the current one
(`docs/architecture.md`, "Database").

### Adding a table or a query

A migration that creates a table grants it in the same file to the group
roles of the services that use it, and adds its row to the table below. A
new query that reaches a table or a verb its service lacks needs a
migration with the grant. There are no default privileges, on purpose:
every grant is a decision.

Rules that shape the grants:

- `UPDATE` and `DELETE` read the columns in `WHERE` and `RETURNING`, and
  `INSERT ... RETURNING` or `ON CONFLICT` reads columns, so each comes with
  `SELECT`.
- `SELECT ... FOR UPDATE` (or `FOR SHARE`) needs `UPDATE` on at least one
  column of the table.
- A `BIGSERIAL` or `nextval` default needs `USAGE` on the sequence.
- Foreign key checks and `ON DELETE CASCADE` run as the table owner: a
  referenced table needs no grant for them.

`shared/db/roles_test.go` reads the table below and fails when the grants
in the database differ from it in either direction, or when a table of the
application schemas has no row. Each service's store tests run as its role
(`testutil.NewServiceDSN`), which catches a missing grant, and assert a few
statements outside it are refused (`testutil.AssertPermissionDenied`).

### Grants

`S` SELECT, `I` INSERT, `U` UPDATE, `D` DELETE, `U(col)` UPDATE on listed
columns only, `USAGE` on a sequence. An empty row is a table no service uses
yet.

Every group role also has `CONNECT` on the database
(`migrations/038_service_roles_connect.up.sql`), so the service logins do not
depend on `PUBLIC` having it: the cluster's Postgres operator creates the
database without it. `TestServiceRolesConnectWithoutPublicConnect` revokes
it from `PUBLIC` and checks the logins connect only after that grant.

| Object | svc_game | svc_auth | svc_user | svc_chat | svc_rating | svc_notification |
|---|---|---|---|---|---|---|
| `public.players` | SI | SI U(avatar_url) | SU | S | S | |
| `public.player_settings` | | | SIU | | | |
| `public.player_sessions` | | SIUD | SU | | | |
| `public.refresh_tokens` | | SIUD | | | | |
| `public.allowed_emails` | | S | SIUD | | | |
| `public.oauth_identities` | | SIU | S | | | |
| `public.rooms` | SIUD | | | | | |
| `public.room_players` | SID U(seat) | | | S | | |
| `public.room_settings` | SIU | | | | | |
| `public.game_configs` | S | | | | | |
| `public.room_invitations` | | | | | | |
| `public.room_messages` | | | | SIU | | |
| `public.direct_messages` | | | | SIU | | |
| `public.dm_read_audit_windows` | | | | SIU | | |
| `public.notifications` | | | | | | SIU |
| `public.game_sessions` | SIU | | | | | |
| `public.moves` | SI | | | | | |
| `public.session_events` | SI | | | | | |
| `public.session_events_id_seq` | USAGE | | | | | |
| `public.session_pause_votes` | SID | | | | | |
| `public.session_withdrawals` | SI | | | | | |
| `public.game_results` | SI | | | | | |
| `public.game_result_players` | SI | | | | | |
| `public.rematch_votes` | SID | | | | | |
| `public.simultaneous_commits` | SID | | | | | |
| `public.event_outbox` | SIUD | | | | | |
| `public.task_outbox` | SIUD | | | SIUD | | |
| `public.tournaments` | | | | | | |
| `public.tournament_participants` | | | | | | |
| `public.tournament_rounds` | | | | | | |
| `public.tournament_matches` | | | | | | |
| `users.player_profiles` | | | SIU | | | |
| `users.friendships` | | | SIUD | | | |
| `users.player_mutes` | | | SID | | | |
| `users.bans` | | S | SIU | | | |
| `users.player_reports` | | | SIU | | | |
| `users.player_achievements` | | | SIU | | | |
| `users.achievement_events` | | | SI | | | |
| `users.task_outbox` | | | SIUD | | | |
| `users.feedback` | | | SIU | | | |
| `ratings.ratings` | | | | | SIU | |
| `ratings.rating_history` | | | | | SI | |
| `ratings.rating_history_id_seq` | | | | | USAGE | |
| `admin.audit_logs` | | | SIU | | | |
