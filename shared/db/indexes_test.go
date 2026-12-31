// Package db_test proves the query indexes of the shared migrations with
// EXPLAIN against seeded volumes, and checks the service roles' grants
// against shared/db/README.md. The directory holds no Go code otherwise;
// the migrations it tests live in shared/db/migrations.
package db_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/recess/shared/testutil"
)

// seedSQL fills the tables the hot queries read with a few thousand rows
// each, enough that a sequential scan costs clearly more than an index scan
// so the planner's choice means something. IDs are md5-derived UUIDs, so the
// test can name a player, room or session without reading them back.
//
// Shape: 3000 players; 6000 rooms (60 waiting, 40 in progress, the rest
// finished), two players each, one session each; a result with two players
// per finished session; 5 events per session; 30000 room messages (200 in
// each of the first 150 rooms); 30000 direct messages; 30000 notifications
// (half read); three friendships per player.
const seedSQL = `
INSERT INTO players (id, username, is_bot, created_at)
SELECT md5('p' || i)::uuid, 'Player_' || i, i % 50 = 0, NOW() - (i || ' minutes')::interval
FROM generate_series(1, 3000) AS i;

INSERT INTO rooms (id, code, game_id, owner_id, status, created_at, updated_at)
SELECT md5('r' || i)::uuid, lpad(i::text, 8, '0'),
       CASE WHEN i % 2 = 0 THEN 'tictactoe' ELSE 'rootaccess' END,
       md5('p' || (i % 3000 + 1))::uuid,
       CASE WHEN i <= 60 THEN 'waiting' WHEN i <= 100 THEN 'in_progress' ELSE 'finished' END,
       NOW() - (i || ' minutes')::interval, NOW() - (i || ' minutes')::interval
FROM generate_series(1, 6000) AS i;

INSERT INTO room_players (room_id, player_id, seat)
SELECT md5('r' || i)::uuid, md5('p' || (i % 3000 + 1))::uuid, 0 FROM generate_series(1, 6000) AS i
UNION ALL
SELECT md5('r' || i)::uuid, md5('p' || ((i + 1500) % 3000 + 1))::uuid, 1 FROM generate_series(1, 6000) AS i;

INSERT INTO game_sessions (id, room_id, game_id, started_at, finished_at)
SELECT md5('s' || i)::uuid, md5('r' || i)::uuid,
       CASE WHEN i % 2 = 0 THEN 'tictactoe' ELSE 'rootaccess' END,
       NOW() - (i || ' minutes')::interval,
       CASE WHEN i > 100 THEN NOW() - (i || ' minutes')::interval + INTERVAL '10 minutes' END
FROM generate_series(1, 6000) AS i;

INSERT INTO game_results (id, session_id, game_id, winner_id, ended_by, duration_secs, created_at)
SELECT md5('g' || i)::uuid, md5('s' || i)::uuid,
       CASE WHEN i % 2 = 0 THEN 'tictactoe' ELSE 'rootaccess' END,
       md5('p' || (i % 3000 + 1))::uuid, 'win', 600,
       NOW() - (i || ' minutes')::interval + INTERVAL '10 minutes'
FROM generate_series(101, 6000) AS i;

INSERT INTO game_result_players (result_id, player_id, seat, outcome)
SELECT md5('g' || i)::uuid, md5('p' || (i % 3000 + 1))::uuid, 0, 'win' FROM generate_series(101, 6000) AS i
UNION ALL
SELECT md5('g' || i)::uuid, md5('p' || ((i + 1500) % 3000 + 1))::uuid, 1, 'loss' FROM generate_series(101, 6000) AS i;

INSERT INTO session_events (session_id, stream_id, event_type, occurred_at)
SELECT md5('s' || (i % 6000 + 1))::uuid, 'e-' || i, 'move_applied', NOW() - (i || ' seconds')::interval
FROM generate_series(1, 30000) AS i;

INSERT INTO room_messages (id, room_id, player_id, content, created_at)
SELECT md5('rm' || i)::uuid, md5('r' || (i % 150 + 1))::uuid, md5('p' || (i % 3000 + 1))::uuid,
       'hello ' || i, NOW() - (i || ' seconds')::interval
FROM generate_series(1, 30000) AS i;

INSERT INTO direct_messages (sender_id, receiver_id, content, read_at, created_at)
SELECT md5('p' || (i % 3000 + 1))::uuid, md5('p' || ((i * 7) % 3000 + 1))::uuid, 'hello ' || i,
       CASE WHEN i % 3 = 0 THEN NULL ELSE NOW() END, NOW() - (i || ' seconds')::interval
FROM generate_series(1, 30000) AS i
WHERE i % 3000 <> (i * 7) % 3000;

INSERT INTO notifications (player_id, type, read_at, created_at)
SELECT md5('p' || (i % 3000 + 1))::uuid, 'friend_request',
       CASE WHEN i % 2 = 0 THEN NOW() - INTERVAL '30 days' END, NOW() - (i || ' seconds')::interval
FROM generate_series(1, 30000) AS i;

INSERT INTO users.friendships (requester_id, addressee_id, status)
SELECT md5('p' || i)::uuid, md5('p' || ((i + k * 101) % 3000 + 1))::uuid,
       CASE k WHEN 1 THEN 'accepted' WHEN 2 THEN 'pending' ELSE 'blocked' END
FROM generate_series(1, 3000) AS i, generate_series(1, 3) AS k;

ANALYZE;
`

// indexCase is one production query (copied from its store, with the
// service named) and the indexes its plan must use.
type indexCase struct {
	name    string
	query   string
	args    []any
	indexes []string
	// anyOf accepts a plan that uses at least one of indexes instead of
	// all of them, for queries more than one index can serve equally well.
	anyOf bool
}

func player(i int) string { return md5UUID("p", i) }

// md5UUID mirrors seedSQL's md5(prefix || i)::uuid IDs: Postgres reads the
// 32 hex digits of the digest as a UUID.
func md5UUID(prefix string, i int) string {
	sum := md5.Sum(fmt.Appendf(nil, "%s%d", prefix, i))
	h := hex.EncodeToString(sum[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func indexCases() []indexCase {
	p := player(42)
	return []indexCase{
		{
			name: "game-server GetPlayerStats",
			query: `SELECT
			     COUNT(*) FILTER (WHERE outcome <> 'aborted'),
			     COUNT(*) FILTER (WHERE outcome = 'win'),
			     COUNT(*) FILTER (WHERE outcome = 'loss'),
			     COUNT(*) FILTER (WHERE outcome = 'draw'),
			     COUNT(*) FILTER (WHERE outcome = 'forfeit')
			 FROM game_result_players
			 WHERE player_id = $1`,
			args:    []any{p},
			indexes: []string{"idx_game_result_players_player"},
		},
		{
			name: "game-server ListPlayerMatches",
			query: `SELECT gr.id, gr.session_id, gr.game_id, grp.outcome,
			        gr.ended_by, gr.duration_secs, gr.created_at,
			        op.id, op.username, op.is_bot, op.bot_profile,
			        gr.team_outcome, gr.team_score, gr.team_max_score
			 FROM game_results gr
			 JOIN game_result_players grp ON grp.result_id = gr.id
			 LEFT JOIN LATERAL (
			   SELECT p.id, p.username, p.is_bot, p.bot_profile
			   FROM game_result_players g2
			   JOIN players p ON p.id = g2.player_id
			   WHERE g2.result_id = gr.id AND g2.player_id <> $1
			   ORDER BY g2.seat
			   LIMIT 1
			 ) op ON TRUE
			 WHERE grp.player_id = $1
			 ORDER BY gr.created_at DESC
			 LIMIT $2 OFFSET $3`,
			args:    []any{p, 20, 0},
			indexes: []string{"idx_game_result_players_player"},
		},
		{
			name: "game-server ListPlayerGameStats (results CTE)",
			query: `SELECT gr.game_id, grp.outcome, gr.created_at, gr.id
			    FROM game_result_players grp
			    JOIN game_results gr ON gr.id = grp.result_id
			    WHERE grp.player_id = $1 AND grp.outcome <> 'aborted'`,
			args:    []any{p},
			indexes: []string{"idx_game_result_players_player"},
		},
		{
			name: "game-server ListPlayerHistory",
			query: `SELECT gr.id, gr.session_id, gr.game_id, gr.winner_id, gr.is_draw,
			        gr.ended_by, gr.duration_secs, gr.created_at,
			        gr.team_outcome, gr.team_score, gr.team_max_score
			 FROM game_results gr
			 JOIN game_result_players grp ON grp.result_id = gr.id
			 WHERE grp.player_id = $1
			 ORDER BY gr.created_at DESC
			 LIMIT $2 OFFSET $3`,
			args:    []any{p, 20, 0},
			indexes: []string{"idx_game_result_players_player"},
		},
		{
			name:    "game-server CountPlayerMatches",
			query:   `SELECT COUNT(*) FROM game_result_players WHERE player_id = $1`,
			args:    []any{p},
			indexes: []string{"idx_game_result_players_player"},
		},
		{
			name: "game-server IsPlayerInActiveRoom",
			query: `SELECT EXISTS(
				SELECT 1 FROM room_players rp
				JOIN rooms r ON r.id = rp.room_id
				WHERE rp.player_id = $1
				AND r.status IN ('waiting', 'in_progress')
				AND r.deleted_at IS NULL
			)`,
			args:    []any{p},
			indexes: []string{"idx_room_players_player"},
		},
		{
			name: "game-server ListActiveSessions",
			query: `SELECT gs.id, gs.room_id, gs.game_id, gs.name, gs.state, gs.mode, gs.move_count,
			        gs.suspend_count, gs.suspended_at, gs.suspended_reason,
			        gs.ready_players,
			        gs.turn_timeout_secs, gs.last_move_at,
			        gs.started_at, gs.finished_at, gs.deleted_at
			 FROM game_sessions gs
			 JOIN room_players rp ON rp.room_id = gs.room_id
			 WHERE rp.player_id = $1
			   AND gs.finished_at IS NULL
			   AND gs.deleted_at IS NULL
			   AND NOT EXISTS (
			       SELECT 1 FROM session_withdrawals sw
			       WHERE sw.session_id = gs.id AND sw.player_id = $1)
			 ORDER BY gs.started_at DESC`,
			args:    []any{p},
			indexes: []string{"idx_room_players_player"},
		},
		{
			name: "game-server ListWaitingRooms",
			query: `SELECT id, code, game_id, owner_id, status, max_players,
			        turn_timeout_secs, created_at, updated_at, deleted_at
			 FROM rooms WHERE status = 'waiting' AND deleted_at IS NULL
			 ORDER BY created_at DESC
			 LIMIT $1 OFFSET $2`,
			args:    []any{20, 0},
			indexes: []string{"idx_rooms_waiting_created"},
		},
		{
			name:    "game-server CountWaitingRooms",
			query:   `SELECT COUNT(*) FROM rooms WHERE status = 'waiting' AND deleted_at IS NULL`,
			indexes: []string{"idx_rooms_waiting_created"},
		},
		{
			name: "game-server ListSessionEvents",
			query: `SELECT id, session_id, stream_id, event_type, player_id, payload, occurred_at
			 FROM session_events
			 WHERE session_id = $1
			 ORDER BY occurred_at ASC, id ASC`,
			args:    []any{md5UUID("s", 7)},
			indexes: []string{"idx_session_events_session"},
		},
		{
			name: "chat-service GetRoomMessages",
			query: `SELECT id, room_id, player_id, content, gif, reported, hidden, created_at
			 FROM room_messages
			 WHERE room_id = $1
			 ORDER BY created_at DESC, id DESC
			 LIMIT $2`,
			args:    []any{md5UUID("r", 7), 51},
			indexes: []string{"idx_room_messages_room_created"},
		},
		{
			name: "chat-service GetRoomMessages (older page)",
			query: `SELECT id, room_id, player_id, content, gif, reported, hidden, created_at
			 FROM room_messages
			 WHERE room_id = $1 AND (created_at, id) < ($2, $3)
			 ORDER BY created_at DESC, id DESC
			 LIMIT $4`,
			// The seed spans about 8 hours back from now: the cursor sits
			// inside the room's history, as a real older page does.
			args:    []any{md5UUID("r", 7), time.Now().Add(-4 * time.Hour), md5UUID("rm", 1), 51},
			indexes: []string{"idx_room_messages_room_created"},
		},
		{
			name:    "chat-service CountRoomMessages",
			query:   `SELECT COUNT(*) FROM room_messages WHERE room_id = $1`,
			args:    []any{md5UUID("r", 7)},
			indexes: []string{"idx_room_messages_room_created"},
		},
		{
			name: "chat-service GetDMHistory",
			query: `SELECT id, sender_id, receiver_id, content, gif, read_at, reported, hidden, created_at
			 FROM direct_messages
			 WHERE (sender_id = $1 AND receiver_id = $2)
			    OR (sender_id = $2 AND receiver_id = $1)
			 ORDER BY created_at DESC, id DESC
			 LIMIT $3`,
			// seedSQL sends message i from player i%3000+1 to player
			// (i*7)%3000+1, so player 42 (i = 41 mod 3000) writes to 288.
			args: []any{p, player(41*7%3000 + 1), 50},
			// Either composite index serves both arms of the OR: each arm
			// fixes sender and receiver.
			indexes: []string{"idx_direct_messages_sender_receiver", "idx_direct_messages_receiver_sender"},
			anyOf:   true,
		},
		{
			name: "chat-service GetDMHistory (older page)",
			query: `SELECT id, sender_id, receiver_id, content, gif, read_at, reported, hidden, created_at
			 FROM direct_messages
			 WHERE ((sender_id = $1 AND receiver_id = $2)
			     OR (sender_id = $2 AND receiver_id = $1))
			   AND (created_at, id) < ($3, $4)
			 ORDER BY created_at DESC, id DESC
			 LIMIT $5`,
			args:    []any{p, player(41*7%3000 + 1), "2100-01-01T00:00:00Z", md5UUID("dm", 1), 50},
			indexes: []string{"idx_direct_messages_sender_receiver", "idx_direct_messages_receiver_sender"},
			anyOf:   true,
		},
		{
			name: "chat-service GetUnreadDMCount",
			query: `SELECT COUNT(*) FROM direct_messages
			 WHERE receiver_id = $1 AND read_at IS NULL AND hidden = false`,
			args:    []any{p},
			indexes: []string{"idx_direct_messages_receiver_sender"},
		},
		{
			// EXPLAIN without ANALYZE plans the UPDATE without running it.
			name: "chat-service MarkDMConversationRead",
			query: `UPDATE direct_messages
			 SET read_at = NOW()
			 WHERE receiver_id = $1 AND sender_id = $2 AND read_at IS NULL
			 RETURNING id`,
			args: []any{player(41*7%3000 + 1), p},
			// Both composite indexes fix sender and receiver.
			indexes: []string{"idx_direct_messages_sender_receiver", "idx_direct_messages_receiver_sender"},
			anyOf:   true,
		},
		{
			name: "chat-service ListDMConversations (conversations CTE)",
			query: `SELECT DISTINCT
				CASE WHEN sender_id = $1 THEN receiver_id ELSE sender_id END as other_id
			FROM direct_messages
			WHERE sender_id = $1 OR receiver_id = $1`,
			args:    []any{p},
			indexes: []string{"idx_direct_messages_sender_receiver", "idx_direct_messages_receiver_sender"},
		},
		{
			name: "notification-service List",
			query: `SELECT id, player_id, type, payload, read_at, action_taken, action_expires_at, created_at
			FROM notifications
			WHERE player_id = $1
			  AND (read_at IS NULL OR (read_at IS NOT NULL AND $2 AND read_at > $3))
			ORDER BY created_at DESC
			LIMIT $4 OFFSET $5`,
			args:    []any{p, true, "2000-01-01T00:00:00Z", 20, 0},
			indexes: []string{"idx_notifications_player_created"},
		},
		{
			name: "notification-service CountNotifications",
			query: `SELECT COUNT(*) FROM notifications
			WHERE player_id = $1
			  AND (read_at IS NULL OR (read_at IS NOT NULL AND $2 AND read_at > $3))`,
			args:    []any{p, true, "2000-01-01T00:00:00Z"},
			indexes: []string{"idx_notifications_player_created"},
		},
		{
			name: "user-service ListFriends",
			query: `SELECT
				CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END AS friend_id,
				p.username, p.avatar_url, pp.avatar, f.status, f.created_at
			FROM users.friendships f
			JOIN public.players p ON p.id = CASE WHEN f.requester_id = $1 THEN f.addressee_id ELSE f.requester_id END
			LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
			WHERE (f.requester_id = $1 OR f.addressee_id = $1) AND f.status = 'accepted'`,
			args:    []any{p},
			indexes: []string{"idx_friendships_addressee_status"},
		},
		{
			name: "user-service ListPendingFriendRequests",
			query: `SELECT f.requester_id, p.username, p.avatar_url, pp.avatar, f.status, f.created_at
			FROM users.friendships f
			JOIN public.players p ON p.id = f.requester_id
			LEFT JOIN users.player_profiles pp ON pp.player_id = p.id
			WHERE f.addressee_id = $1 AND f.status = 'pending'
			ORDER BY f.created_at DESC`,
			args:    []any{p},
			indexes: []string{"idx_friendships_addressee_status"},
		},
		{
			name: "user-service FindPlayerByUsername",
			query: `SELECT id, username, avatar_url, role, is_bot, created_at, deleted_at
			 FROM players
			 WHERE LOWER(username) = LOWER($1) AND deleted_at IS NULL AND is_bot = FALSE`,
			args:    []any{"PLAYER_42"},
			indexes: []string{"idx_players_username_lower"},
		},
	}
}

// TestQueryIndexesUsed runs EXPLAIN on each hot query at seeded volumes and
// checks two things: the plan uses the expected indexes (with sequential
// scans allowed, so it is the planner's own choice), and the plan costs less
// than the best plan the planner finds once those indexes are dropped. The
// drop runs in a rolled-back transaction, so each case sees every index.
func TestQueryIndexesUsed(t *testing.T) {
	ctx := context.Background()
	dsn := testutil.NewTestDB(t, testutil.AllMigrations(t)...)
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	if _, err := conn.Exec(ctx, seedSQL); err != nil {
		t.Fatalf("seed: %v", err)
	}

	for _, tc := range indexCases() {
		t.Run(tc.name, func(t *testing.T) {
			withPlan, withCost := explain(ctx, t, conn, tc.query, tc.args)
			used := indexNames(withPlan)
			if tc.anyOf {
				if !slices.ContainsFunc(tc.indexes, func(idx string) bool { return used[idx] }) {
					t.Errorf("plan uses none of %v (uses %v):\n%s", tc.indexes, keys(used), withPlan.text)
				}
			} else {
				for _, idx := range tc.indexes {
					if !used[idx] {
						t.Errorf("plan does not use %s (uses %v):\n%s", idx, keys(used), withPlan.text)
					}
				}
			}

			tx, err := conn.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			for _, idx := range tc.indexes {
				if _, err := tx.Exec(ctx, "DROP INDEX "+schemaOf(idx)+pgx.Identifier{idx}.Sanitize()); err != nil {
					t.Fatalf("drop %s: %v", idx, err)
				}
			}
			_, withoutCost := explain(ctx, t, tx, tc.query, tc.args)
			t.Logf("total cost %.2f with %v, %.2f without", withCost, tc.indexes, withoutCost)
			if withCost >= withoutCost {
				t.Errorf("plan with %v costs %.2f, not less than %.2f without", tc.indexes, withCost, withoutCost)
			}
		})
	}
}

// schemaOf returns the schema prefix DROP INDEX needs for an index outside
// public.
func schemaOf(idx string) string {
	if strings.HasPrefix(idx, "idx_friendships_") {
		return "users."
	}
	return ""
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type planNode struct {
	NodeType  string     `json:"Node Type"`
	IndexName string     `json:"Index Name"`
	TotalCost float64    `json:"Total Cost"`
	Plans     []planNode `json:"Plans"`
}

type plan struct {
	root planNode
	text string
}

// explain returns the plan of query with args bound (a custom plan, as an
// unnamed extended-protocol statement gets) and its total cost.
func explain(ctx context.Context, t *testing.T, q querier, query string, args []any) (plan, float64) {
	t.Helper()
	var raw []byte
	if err := q.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+query, args...).Scan(&raw); err != nil {
		t.Fatalf("explain: %v", err)
	}
	var out []struct {
		Plan planNode `json:"Plan"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out) != 1 {
		t.Fatalf("decode plan: %v (%s)", err, raw)
	}
	return plan{root: out[0].Plan, text: string(raw)}, out[0].Plan.TotalCost
}

func indexNames(p plan) map[string]bool {
	names := map[string]bool{}
	var walk func(n planNode)
	walk = func(n planNode) {
		if n.IndexName != "" {
			names[n.IndexName] = true
		}
		for _, c := range n.Plans {
			walk(c)
		}
	}
	walk(p.root)
	return names
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
