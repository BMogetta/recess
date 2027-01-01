package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/pgpool"
)

// querier is the common interface satisfied by both *pgxpool.Pool and pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PGStore is the PostgreSQL implementation of Store.
type PGStore struct {
	pool *pgxpool.Pool
	tx   pgx.Tx // non-nil when inside a WithTx callback
}

// db returns the active querier — the transaction if inside WithTx, otherwise
// the connection pool.
func (s *PGStore) db() querier {
	if s.tx != nil {
		return s.tx
	}
	return s.pool
}

// New creates a new PGStore and verifies the connection; opts tune the
// pool (pgpool.WithDSNFile).
func New(ctx context.Context, databaseURL string, opts ...pgpool.Option) (*PGStore, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// Not wrapped: pgconn redacts the password from a malformed
		// string only on a best-effort basis.
		return nil, errors.New("failed to parse database URL: invalid connection string")
	}

	pool, err := pgpool.NewWithConfig(ctx, config, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}
	return &PGStore{pool: pool}, nil
}

// Close releases the connection pool.
func (s *PGStore) Close() {
	s.pool.Close()
}

// Ping checks that the database answers, for the readiness probe.
func (s *PGStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// WithTx executes fn inside a database transaction. The Store passed to fn
// routes all queries through the transaction. If fn returns an error, the
// transaction is rolled back; otherwise it is committed.
func (s *PGStore) WithTx(ctx context.Context, fn func(Store) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("WithTx begin: %w", err)
	}
	defer tx.Rollback(ctx)

	txStore := &PGStore{pool: s.pool, tx: tx}
	if err := fn(txStore); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Exec runs a raw SQL statement. Used for applying migrations in tests.
func (s *PGStore) Exec(ctx context.Context, sql string) error {
	_, err := s.pool.Exec(ctx, sql)
	return err
}

// --- Players -----------------------------------------------------------------

func (s *PGStore) CreatePlayer(ctx context.Context, username string) (Player, error) {
	row := s.pool.QueryRow(ctx,
		`INSERT INTO players (username)
         VALUES ($1)
         RETURNING id, username, avatar_url, role, is_bot, bot_profile, created_at, deleted_at`,
		username,
	)
	return scanPlayer(row)
}

func (s *PGStore) GetPlayer(ctx context.Context, id uuid.UUID) (Player, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, username, avatar_url, role, is_bot, bot_profile, created_at, deleted_at
		 FROM players WHERE id = $1 AND deleted_at IS NULL`,
		id,
	)
	return scanPlayer(row)
}

func (s *PGStore) GetPlayerByUsername(ctx context.Context, username string) (Player, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, username, avatar_url, role, is_bot, bot_profile, created_at, deleted_at
		 FROM players WHERE username = $1 AND deleted_at IS NULL`,
		username,
	)
	return scanPlayer(row)
}

// CreateBotPlayer runs on the transaction inside WithTx, so add-bot can roll
// the row back when seating the bot fails.
func (s *PGStore) CreateBotPlayer(ctx context.Context, username, profile string) (Player, error) {
	row := s.db().QueryRow(ctx,
		`INSERT INTO players (username, is_bot, bot_profile)
         VALUES ($1, TRUE, NULLIF($2, ''))
         RETURNING id, username, avatar_url, role, is_bot, bot_profile, created_at, deleted_at`,
		username, profile,
	)
	return scanPlayer(row)
}

func (s *PGStore) UpdateRoomOwner(ctx context.Context, roomID, newOwnerID uuid.UUID) error {
	_, err := s.db().Exec(ctx,
		`UPDATE rooms SET owner_id = $1, updated_at = NOW() WHERE id = $2`,
		newOwnerID, roomID,
	)
	if err != nil {
		return fmt.Errorf("UpdateRoomOwner: %w", err)
	}
	return nil
}

func (s *PGStore) DeleteRoom(ctx context.Context, roomID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM room_players WHERE room_id = $1`,
		roomID,
	)
	if err != nil {
		return fmt.Errorf("DeleteRoom: remove players: %w", err)
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE rooms SET status = 'finished', updated_at = NOW() WHERE id = $1`,
		roomID,
	)
	if err != nil {
		return fmt.Errorf("DeleteRoom: close room: %w", err)
	}
	return nil
}

// --- Rooms -------------------------------------------------------------------

// CreateRoom inserts a new room and its default settings in a single transaction.
func (s *PGStore) CreateRoom(ctx context.Context, params CreateRoomParams) (Room, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Room{}, fmt.Errorf("CreateRoom: begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx,
		`INSERT INTO rooms (code, game_id, owner_id, max_players, turn_timeout_secs)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, code, game_id, owner_id, status, max_players,
		           turn_timeout_secs, created_at, updated_at, deleted_at`,
		params.Code, params.GameID, params.OwnerID, params.MaxPlayers,
		params.TurnTimeoutSecs,
	)
	room, err := scanRoom(row)
	if err != nil {
		return Room{}, fmt.Errorf("CreateRoom: insert room: %w", err)
	}

	for key, value := range params.DefaultSettings {
		_, err := tx.Exec(ctx,
			`INSERT INTO room_settings (room_id, key, value)
			 VALUES ($1, $2, $3)`,
			room.ID, key, value,
		)
		if err != nil {
			return Room{}, fmt.Errorf("CreateRoom: insert setting %q: %w", key, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Room{}, fmt.Errorf("CreateRoom: commit: %w", err)
	}

	return room, nil
}

func (s *PGStore) GetRoom(ctx context.Context, id uuid.UUID) (Room, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, code, game_id, owner_id, status, max_players,
		        turn_timeout_secs, created_at, updated_at, deleted_at
		 FROM rooms WHERE id = $1 AND deleted_at IS NULL`,
		id,
	)
	return scanRoom(row)
}

func (s *PGStore) GetRoomByCode(ctx context.Context, code string) (Room, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, code, game_id, owner_id, status, max_players,
		        turn_timeout_secs, created_at, updated_at, deleted_at
		 FROM rooms WHERE code = $1 AND deleted_at IS NULL`,
		code,
	)
	return scanRoom(row)
}

func (s *PGStore) UpdateRoomStatus(ctx context.Context, id uuid.UUID, status RoomStatus) error {
	_, err := s.db().Exec(ctx,
		`UPDATE rooms SET status = $1, updated_at = NOW() WHERE id = $2`,
		status, id,
	)
	if err != nil {
		return fmt.Errorf("UpdateRoomStatus: %w", err)
	}
	return nil
}

// openRoomsFilter selects the rooms open to join, for a query on rooms r
// that binds $1 to RankedRoomSetting and $2 to SessionModeRanked: waiting,
// not solo (one seat) and not ranked.
const openRoomsFilter = `r.status = 'waiting' AND r.deleted_at IS NULL AND r.max_players <> 1
		   AND NOT EXISTS (
		       SELECT 1 FROM room_settings rs
		       WHERE rs.room_id = r.id AND rs.key = $1 AND rs.value = $2)`

func (s *PGStore) ListWaitingRooms(ctx context.Context, limit, offset int) ([]Room, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, code, game_id, owner_id, status, max_players,
		        turn_timeout_secs, created_at, updated_at, deleted_at
		 FROM rooms r WHERE `+openRoomsFilter+`
		 ORDER BY created_at DESC
		 LIMIT $3 OFFSET $4`,
		RankedRoomSetting, string(SessionModeRanked), limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("ListWaitingRooms: %w", err)
	}
	defer rows.Close()

	rooms := []Room{}
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

func (s *PGStore) CountWaitingRooms(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM rooms r WHERE `+openRoomsFilter,
		RankedRoomSetting, string(SessionModeRanked),
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountWaitingRooms: %w", err)
	}
	return count, nil
}

func (s *PGStore) SoftDeleteRoom(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE rooms SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1`,
		id,
	)
	if err != nil {
		return fmt.Errorf("SoftDeleteRoom: %w", err)
	}
	return nil
}

// --- Room settings -----------------------------------------------------------

func (s *PGStore) GetRoomSettings(ctx context.Context, roomID uuid.UUID) (map[string]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT key, value FROM room_settings WHERE room_id = $1`,
		roomID,
	)
	if err != nil {
		return nil, fmt.Errorf("GetRoomSettings: %w", err)
	}
	defer rows.Close()

	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("GetRoomSettings scan: %w", err)
		}
		settings[key] = value
	}
	return settings, rows.Err()
}

func (s *PGStore) SetRoomSetting(ctx context.Context, roomID uuid.UUID, key, value string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO room_settings (room_id, key, value)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (room_id, key) DO UPDATE
		   SET value      = EXCLUDED.value,
		       updated_at = NOW()`,
		roomID, key, value,
	)
	if err != nil {
		return fmt.Errorf("SetRoomSetting: %w", err)
	}
	return nil
}

// --- Room players ------------------------------------------------------------

func (s *PGStore) AddPlayerToRoom(ctx context.Context, roomID, playerID uuid.UUID, seat int) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO room_players (room_id, player_id, seat) VALUES ($1, $2, $3)`,
		roomID, playerID, seat,
	)
	if err != nil {
		return fmt.Errorf("AddPlayerToRoom: %w", err)
	}
	return nil
}

func (s *PGStore) AddPlayerToRoomNextSeat(ctx context.Context, roomID, playerID uuid.UUID) (int, error) {
	if s.tx != nil {
		return addPlayerToRoomNextSeat(ctx, s.tx, roomID, playerID)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("AddPlayerToRoomNextSeat begin: %w", err)
	}
	defer tx.Rollback(ctx)
	seat, err := addPlayerToRoomNextSeat(ctx, tx, roomID, playerID)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("AddPlayerToRoomNextSeat commit: %w", err)
	}
	return seat, nil
}

// addPlayerToRoomNextSeat must run inside a transaction: the room row lock
// serializes concurrent joins (and StartGame's status update) on one room.
func addPlayerToRoomNextSeat(ctx context.Context, tx pgx.Tx, roomID, playerID uuid.UUID) (int, error) {
	var status string
	var maxPlayers int
	err := tx.QueryRow(ctx,
		`SELECT status, max_players FROM rooms
		 WHERE id = $1 AND deleted_at IS NULL
		 FOR UPDATE`,
		roomID,
	).Scan(&status, &maxPlayers)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrSeatRoomNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("AddPlayerToRoomNextSeat lock room: %w", err)
	}
	if status != string(RoomStatusWaiting) {
		return 0, ErrSeatRoomNotWaiting
	}

	rows, err := tx.Query(ctx,
		`SELECT player_id, seat FROM room_players WHERE room_id = $1`, roomID)
	if err != nil {
		return 0, fmt.Errorf("AddPlayerToRoomNextSeat list seats: %w", err)
	}
	taken := map[int]bool{}
	count := 0
	for rows.Next() {
		var pid uuid.UUID
		var seat int
		if err := rows.Scan(&pid, &seat); err != nil {
			rows.Close()
			return 0, fmt.Errorf("AddPlayerToRoomNextSeat scan: %w", err)
		}
		if pid == playerID {
			rows.Close()
			return 0, ErrSeatAlreadyInRoom
		}
		taken[seat] = true
		count++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("AddPlayerToRoomNextSeat list seats: %w", err)
	}
	if count >= maxPlayers {
		return 0, ErrSeatRoomFull
	}

	seat := 0
	for taken[seat] {
		seat++
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO room_players (room_id, player_id, seat) VALUES ($1, $2, $3)`,
		roomID, playerID, seat,
	); err != nil {
		return 0, fmt.Errorf("AddPlayerToRoomNextSeat insert: %w", err)
	}
	return seat, nil
}

func (s *PGStore) RemovePlayerFromRoom(ctx context.Context, roomID, playerID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM room_players WHERE room_id = $1 AND player_id = $2`,
		roomID, playerID,
	)
	if err != nil {
		return fmt.Errorf("RemovePlayerFromRoom: %w", err)
	}
	return nil
}

// IsPlayerInActiveRoom skips a seat whose player withdrew from the room's
// latest session, like ListActiveSessions and ListPlayersInGame skip it for
// the running one: the seat stays for the session's result, but no longer
// holds the player. The latest session, finished or not, so the seat stays
// free between the finish and the room's status update (and if that update
// is lost); a rematch claim frees the seat before the room waits again. Only
// a seat taken before the withdrawal is skipped: a player who takes a seat
// again once the room reopened is held by it.
func (s *PGStore) IsPlayerInActiveRoom(ctx context.Context, playerID uuid.UUID) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM room_players rp
			JOIN rooms r ON r.id = rp.room_id
			WHERE rp.player_id = $1
			AND r.status IN ('waiting', 'in_progress')
			AND r.deleted_at IS NULL
			AND NOT EXISTS (
				SELECT 1 FROM session_withdrawals sw
				WHERE sw.player_id = rp.player_id
				  AND sw.withdrawn_at >= rp.joined_at
				  AND sw.session_id = (
				      SELECT gs.id FROM game_sessions gs
				      WHERE gs.room_id = r.id AND gs.deleted_at IS NULL
				      ORDER BY gs.started_at DESC LIMIT 1))
		)`, playerID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("IsPlayerInActiveRoom: %w", err)
	}
	return exists, nil
}

func (s *PGStore) RemoveWithdrawnSeats(ctx context.Context, roomID, sessionID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockRoom(ctx, tx, roomID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`DELETE FROM room_players rp
			  USING session_withdrawals sw
			  WHERE rp.room_id = $1 AND sw.session_id = $2 AND sw.player_id = rp.player_id
			 RETURNING rp.player_id`,
			roomID, sessionID,
		)
		if err != nil {
			return err
		}
		if ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
			return err
		}
		return compactRoomSeats(ctx, tx, roomID)
	})
	if err != nil {
		return nil, fmt.Errorf("RemoveWithdrawnSeats: %w", err)
	}
	return ids, nil
}

// inTx runs fn in the store's transaction, or in a new one it commits.
func (s *PGStore) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	if s.tx != nil {
		return fn(s.tx)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// lockRoom takes the room row lock that joins (addPlayerToRoomNextSeat) also
// take, so seats are not renumbered under a concurrent join.
func lockRoom(ctx context.Context, tx pgx.Tx, roomID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM rooms WHERE id = $1 FOR UPDATE`, roomID); err != nil {
		return fmt.Errorf("lock room: %w", err)
	}
	return nil
}

// compactRoomSeats renumbers the seats of roomID 0..n-1 in seat order. The
// seats go through negative values first, because the (room_id, seat)
// unique constraint is checked row by row within one UPDATE.
func compactRoomSeats(ctx context.Context, tx pgx.Tx, roomID uuid.UUID) error {
	if _, err := tx.Exec(ctx,
		`UPDATE room_players rp
		    SET seat = -1 - r.new_seat
		   FROM (SELECT player_id,
		                ROW_NUMBER() OVER (ORDER BY seat, joined_at, player_id) - 1 AS new_seat
		           FROM room_players WHERE room_id = $1) r
		  WHERE rp.room_id = $1 AND rp.player_id = r.player_id AND rp.seat <> r.new_seat`,
		roomID,
	); err != nil {
		return fmt.Errorf("renumber seats: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE room_players SET seat = -1 - seat WHERE room_id = $1 AND seat < 0`,
		roomID,
	); err != nil {
		return fmt.Errorf("renumber seats: %w", err)
	}
	return nil
}

// ListPlayersInGame reports the live game of each of playerIDs. A room counts
// as ranked when either its session or its session_mode setting says so. A
// player who withdrew from the session is no longer in it, but stays in the
// seated list, so a withdrawn viewer still cannot watch their own table.
func (s *PGStore) ListPlayersInGame(ctx context.Context, playerIDs []uuid.UUID) ([]PlayerInGame, error) {
	if len(playerIDs) == 0 {
		return []PlayerInGame{}, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (rp.player_id)
		        rp.player_id, r.id, r.game_id, gs.mode,
		        COALESCE(sm.value, ''), COALESCE(sp.value, ''), COALESCE(vis.value, ''),
		        ARRAY(SELECT o.player_id FROM room_players o WHERE o.room_id = r.id ORDER BY o.seat)
		   FROM room_players rp
		   JOIN rooms r ON r.id = rp.room_id
		   JOIN game_sessions gs ON gs.room_id = r.id
		   LEFT JOIN room_settings sm ON sm.room_id = r.id AND sm.key = 'session_mode'
		   LEFT JOIN room_settings sp ON sp.room_id = r.id AND sp.key = 'allow_spectators'
		   LEFT JOIN room_settings vis ON vis.room_id = r.id AND vis.key = 'room_visibility'
		  WHERE rp.player_id = ANY($1)
		    AND r.status = 'in_progress' AND r.deleted_at IS NULL
		    AND gs.finished_at IS NULL AND gs.deleted_at IS NULL
		    AND NOT EXISTS (
		        SELECT 1 FROM session_withdrawals sw
		        WHERE sw.session_id = gs.id AND sw.player_id = rp.player_id)
		  ORDER BY rp.player_id, gs.started_at DESC`,
		playerIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("ListPlayersInGame: %w", err)
	}
	defer rows.Close()

	out := []PlayerInGame{}
	for rows.Next() {
		var g PlayerInGame
		var mode, sessionMode, allowSpectators, visibility string
		if err := rows.Scan(&g.PlayerID, &g.RoomID, &g.GameID, &mode,
			&sessionMode, &allowSpectators, &visibility, &g.SeatedPlayerIDs); err != nil {
			return nil, fmt.Errorf("ListPlayersInGame scan: %w", err)
		}
		g.Mode = SessionMode(mode)
		if sessionMode == string(SessionModeRanked) {
			g.Mode = SessionModeRanked
		}
		g.AllowSpectators = allowSpectators == "yes"
		g.Private = visibility == "private"
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *PGStore) ListRoomPlayers(ctx context.Context, roomID uuid.UUID) ([]RoomPlayer, error) {
	rows, err := s.db().Query(ctx,
		`SELECT room_id, player_id, seat, joined_at
		 FROM room_players WHERE room_id = $1 ORDER BY seat`,
		roomID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListRoomPlayers: %w", err)
	}
	defer rows.Close()

	players := []RoomPlayer{}
	for rows.Next() {
		var rp RoomPlayer
		if err := rows.Scan(&rp.RoomID, &rp.PlayerID, &rp.Seat, &rp.JoinedAt); err != nil {
			return nil, fmt.Errorf("ListRoomPlayers scan: %w", err)
		}
		players = append(players, rp)
	}
	return players, rows.Err()
}

// --- Game sessions -----------------------------------------------------------

func (s *PGStore) CreateGameSession(ctx context.Context, roomID uuid.UUID, gameID string, initialState []byte, turnTimeoutSecs *int, mode SessionMode) (GameSession, error) {
	row := s.db().QueryRow(ctx,
		`INSERT INTO game_sessions (room_id, game_id, state, turn_timeout_secs, mode)
         VALUES ($1, $2, $3, $4, $5)
         RETURNING id, room_id, game_id, name, state, mode, move_count, suspend_count,
                   suspended_at, suspended_reason, ready_players,
                   turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo`,
		roomID, gameID, initialState, turnTimeoutSecs, mode,
	)
	gs, err := scanSession(row)
	if isActiveSessionExists(err) {
		return GameSession{}, ErrActiveSessionExists
	}
	return gs, err
}

// isActiveSessionExists reports whether err is the unique violation of
// game_sessions_one_active_per_room: the room already has an active session.
func isActiveSessionExists(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "game_sessions_one_active_per_room"
}

// CreateSoloGameSession inserts a solo session: casual, with no turn timeout.
func (s *PGStore) CreateSoloGameSession(ctx context.Context, roomID uuid.UUID, gameID string, initialState []byte) (GameSession, error) {
	row := s.db().QueryRow(ctx,
		`INSERT INTO game_sessions (room_id, game_id, state, turn_timeout_secs, mode, solo)
         VALUES ($1, $2, $3, NULL, $4, TRUE)
         RETURNING id, room_id, game_id, name, state, mode, move_count, suspend_count,
                   suspended_at, suspended_reason, ready_players,
                   turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo`,
		roomID, gameID, initialState, SessionModeCasual,
	)
	gs, err := scanSession(row)
	if isActiveSessionExists(err) {
		return GameSession{}, ErrActiveSessionExists
	}
	return gs, err
}

func (s *PGStore) GetGameSession(ctx context.Context, id uuid.UUID) (GameSession, error) {
	row := s.db().QueryRow(ctx,
		`SELECT id, room_id, game_id, name, state, mode, move_count,
		        suspend_count, suspended_at, suspended_reason, ready_players,
		        turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo
		 FROM game_sessions WHERE id = $1 AND deleted_at IS NULL`,
		id,
	)
	return scanSession(row)
}

func (s *PGStore) GetGameResult(ctx context.Context, sessionID uuid.UUID) (GameResult, error) {
	var r GameResult
	var team teamColumns
	err := s.pool.QueryRow(ctx,
		`SELECT id, session_id, game_id, winner_id, loser_id, is_draw, ended_by, created_at,
                team_outcome, team_score, team_max_score
         FROM game_results WHERE session_id = $1`,
		sessionID,
	).Scan(&r.ID, &r.SessionID, &r.GameID, &r.WinnerID, &r.LoserID, &r.IsDraw, &r.EndedBy, &r.CreatedAt,
		&team.outcome, &team.score, &team.maxScore)
	if err != nil {
		return GameResult{}, err
	}
	r.Team = team.result()
	return r, nil
}

func (s *PGStore) GetActiveSessionByRoom(ctx context.Context, roomID uuid.UUID) (GameSession, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, room_id, game_id, name, state, mode, move_count,
		        suspend_count, suspended_at, suspended_reason, ready_players,
		        turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo
		 FROM game_sessions
		 WHERE room_id = $1 AND finished_at IS NULL AND deleted_at IS NULL
		 ORDER BY started_at DESC LIMIT 1`,
		roomID,
	)
	return scanSession(row)
}

// UpdateSessionState is a compare-and-set on move_count. A concurrent writer
// of the same turn blocks on the row lock, then re-evaluates the predicate
// against the committed row and matches nothing, so exactly one move (or
// timeout) per turn succeeds.
func (s *PGStore) UpdateSessionState(ctx context.Context, id uuid.UUID, state []byte, expectedMoveCount int) error {
	tag, err := s.db().Exec(ctx,
		`UPDATE game_sessions SET state = $1, move_count = move_count + 1
		 WHERE id = $2 AND finished_at IS NULL AND move_count = $3`,
		state, id, expectedMoveCount,
	)
	if err != nil {
		return fmt.Errorf("UpdateSessionState: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var finished bool
	err = s.db().QueryRow(ctx,
		`SELECT finished_at IS NOT NULL FROM game_sessions WHERE id = $1`, id,
	).Scan(&finished)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && finished) {
		return fmt.Errorf("UpdateSessionState: %w", ErrSessionFinished)
	}
	if err != nil {
		return fmt.Errorf("UpdateSessionState: %w", err)
	}
	return fmt.Errorf("UpdateSessionState: %w", ErrStaleMoveCount)
}

// FinishSession is a compare-and-set on finished_at. Under READ COMMITTED a
// concurrent finisher blocks on the row lock and then re-evaluates the
// predicate, so only the first transaction to commit affects a row.
func (s *PGStore) FinishSession(ctx context.Context, id uuid.UUID) error {
	tag, err := s.db().Exec(ctx,
		`UPDATE game_sessions SET finished_at = NOW() WHERE id = $1 AND finished_at IS NULL`,
		id,
	)
	if err != nil {
		return fmt.Errorf("FinishSession: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("FinishSession: %w", ErrSessionFinished)
	}
	return nil
}

func (s *PGStore) SuspendSession(ctx context.Context, id uuid.UUID, reason string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE game_sessions
		 SET suspended_at = NOW(),
		     suspended_reason = $1,
		     suspend_count = suspend_count + 1
		 WHERE id = $2`,
		reason, id,
	)
	if err != nil {
		return fmt.Errorf("SuspendSession: %w", err)
	}
	return nil
}

func (s *PGStore) ResumeSession(ctx context.Context, id uuid.UUID) error {
	// After resume, players get 40% of the turn timeout (pause is not free time).
	// Set last_move_at = NOW() - 60% * turn_timeout_secs so the frontend
	// calculates remaining = timeout - elapsed = timeout - 60% = 40%.
	_, err := s.pool.Exec(ctx,
		`UPDATE game_sessions
		 SET last_move_at = NOW() - (COALESCE(turn_timeout_secs, 30) * 0.6) * INTERVAL '1 second',
		     suspended_at = NULL,
		     suspended_reason = NULL
		 WHERE id = $1`,
		id,
	)
	if err != nil {
		return fmt.Errorf("ResumeSession: %w", err)
	}
	return nil
}

func (s *PGStore) ListActiveSessions(ctx context.Context, playerID uuid.UUID) ([]GameSession, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT gs.id, gs.room_id, gs.game_id, gs.name, gs.state, gs.mode, gs.move_count,
		        gs.suspend_count, gs.suspended_at, gs.suspended_reason,
		        gs.ready_players,
		        gs.turn_timeout_secs, gs.last_move_at,
		        gs.started_at, gs.finished_at, gs.deleted_at, gs.solo
		 FROM game_sessions gs
		 JOIN room_players rp ON rp.room_id = gs.room_id
		 WHERE rp.player_id = $1
		   AND gs.finished_at IS NULL
		   AND gs.deleted_at IS NULL
		   AND NOT EXISTS (
		       SELECT 1 FROM session_withdrawals sw
		       WHERE sw.session_id = gs.id AND sw.player_id = $1)
		 ORDER BY gs.started_at DESC`,
		playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListActiveSessions: %w", err)
	}
	defer rows.Close()

	sessions := []GameSession{}
	for rows.Next() {
		gs, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, gs)
	}
	return sessions, rows.Err()
}

func (s *PGStore) SoftDeleteSession(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE game_sessions SET deleted_at = NOW() WHERE id = $1`,
		id,
	)
	if err != nil {
		return fmt.Errorf("SoftDeleteSession: %w", err)
	}
	return nil
}

// GetGameConfig loads the configuration for a game from game_configs.
// Returns a default config if the game has no entry.
func (s *PGStore) GetGameConfig(ctx context.Context, gameID string) (GameConfig, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT game_id, default_timeout_secs, min_timeout_secs, max_timeout_secs, timeout_penalty
		 FROM game_configs WHERE game_id = $1`,
		gameID,
	)
	var c GameConfig
	if err := row.Scan(&c.GameID, &c.DefaultTimeoutSecs, &c.MinTimeoutSecs, &c.MaxTimeoutSecs, &c.TimeoutPenalty); err != nil {
		return GameConfig{
			GameID:             gameID,
			DefaultTimeoutSecs: 60,
			MinTimeoutSecs:     30,
			MaxTimeoutSecs:     600,
			TimeoutPenalty:     PenaltyLoseTurn,
		}, nil
	}
	return c, nil
}

// TouchLastMoveAt updates last_move_at to now for the given session.
func (s *PGStore) TouchLastMoveAt(ctx context.Context, sessionID uuid.UUID) error {
	_, err := s.db().Exec(ctx,
		`UPDATE game_sessions SET last_move_at = NOW() WHERE id = $1`,
		sessionID,
	)
	return err
}

// CountFinishedSessions returns the number of completed sessions for a room.
func (s *PGStore) CountFinishedSessions(ctx context.Context, roomID uuid.UUID) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM game_sessions
		 WHERE room_id = $1 AND finished_at IS NOT NULL AND deleted_at IS NULL`,
		roomID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountFinishedSessions: %w", err)
	}
	return count, nil
}

// GetLastFinishedSession returns the most recently finished session for a room.
func (s *PGStore) GetLastFinishedSession(ctx context.Context, roomID uuid.UUID) (GameSession, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, room_id, game_id, name, state, mode, move_count,
		        suspend_count, suspended_at, suspended_reason, ready_players,
		        turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo
		 FROM game_sessions
		 WHERE room_id = $1 AND finished_at IS NOT NULL AND deleted_at IS NULL
		 ORDER BY finished_at DESC
		 LIMIT 1`,
		roomID,
	)
	return scanSession(row)
}

// --- Moves -------------------------------------------------------------------

func (s *PGStore) RecordMove(ctx context.Context, params RecordMoveParams) (Move, error) {
	row := s.db().QueryRow(ctx,
		`INSERT INTO moves (session_id, player_id, payload, state_after, move_number)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, session_id, player_id, payload, state_after, move_number, applied_at`,
		params.SessionID, params.PlayerID, params.Payload, params.StateAfter, params.MoveNumber,
	)
	var m Move
	if err := row.Scan(&m.ID, &m.SessionID, &m.PlayerID, &m.Payload, &m.StateAfter, &m.MoveNumber, &m.AppliedAt); err != nil {
		return Move{}, fmt.Errorf("RecordMove: %w", err)
	}
	return m, nil
}

func (s *PGStore) RecordWithdrawal(ctx context.Context, sessionID, playerID uuid.UUID, moveNumber int) error {
	if _, err := s.db().Exec(ctx,
		`INSERT INTO session_withdrawals (session_id, player_id, move_number) VALUES ($1, $2, $3)`,
		sessionID, playerID, moveNumber,
	); err != nil {
		return fmt.Errorf("RecordWithdrawal: %w", err)
	}
	return nil
}

func (s *PGStore) ListWithdrawals(ctx context.Context, sessionID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.db().Query(ctx,
		`SELECT player_id FROM session_withdrawals WHERE session_id = $1 ORDER BY move_number`,
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListWithdrawals: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("ListWithdrawals: %w", err)
	}
	return ids, nil
}

func (s *PGStore) ListSessionMoves(ctx context.Context, sessionID uuid.UUID, limit, offset int) ([]Move, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, session_id, player_id, payload, state_after, move_number, applied_at
		 FROM moves WHERE session_id = $1 ORDER BY move_number
		 LIMIT $2 OFFSET $3`,
		sessionID, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("ListSessionMoves: %w", err)
	}
	defer rows.Close()

	moves := []Move{}
	for rows.Next() {
		var m Move
		if err := rows.Scan(&m.ID, &m.SessionID, &m.PlayerID, &m.Payload, &m.StateAfter, &m.MoveNumber, &m.AppliedAt); err != nil {
			return nil, fmt.Errorf("ListSessionMoves scan: %w", err)
		}
		moves = append(moves, m)
	}
	return moves, rows.Err()
}

func (s *PGStore) GetMoveAt(ctx context.Context, sessionID uuid.UUID, moveNumber int) (Move, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT id, session_id, player_id, payload, state_after, move_number, applied_at
		 FROM moves WHERE session_id = $1 AND move_number = $2`,
		sessionID, moveNumber,
	)
	var m Move
	if err := row.Scan(&m.ID, &m.SessionID, &m.PlayerID, &m.Payload, &m.StateAfter, &m.MoveNumber, &m.AppliedAt); err != nil {
		return Move{}, fmt.Errorf("GetMoveAt: %w", err)
	}
	return m, nil
}

// --- Results -----------------------------------------------------------------

func (s *PGStore) CreateGameResult(ctx context.Context, params CreateGameResultParams) (GameResult, error) {
	// When called inside WithTx, use the existing transaction.
	// Otherwise, start a dedicated transaction for atomicity.
	q := s.db()
	needsCommit := s.tx == nil

	var ownTx pgx.Tx
	if needsCommit {
		var err error
		ownTx, err = s.pool.Begin(ctx)
		if err != nil {
			return GameResult{}, fmt.Errorf("CreateGameResult begin tx: %w", err)
		}
		defer ownTx.Rollback(ctx)
		q = ownTx
	}

	var durationSecs *int
	row := q.QueryRow(ctx,
		`SELECT EXTRACT(EPOCH FROM (NOW() - started_at))::INT FROM game_sessions WHERE id = $1`,
		params.SessionID,
	)
	var d int
	if err := row.Scan(&d); err == nil {
		durationSecs = &d
	}

	var gr GameResult
	in := teamColumnsOf(params.Team)
	row = q.QueryRow(ctx,
		`INSERT INTO game_results (session_id, game_id, winner_id, loser_id, is_draw, ended_by, duration_secs,
		                           team_outcome, team_score, team_max_score)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING id, session_id, game_id, winner_id, loser_id, is_draw, ended_by, duration_secs, created_at`,
		params.SessionID, params.GameID, params.WinnerID, params.LoserID, params.IsDraw, params.EndedBy, durationSecs,
		in.outcome, in.score, in.maxScore,
	)
	if err := row.Scan(&gr.ID, &gr.SessionID, &gr.GameID, &gr.WinnerID, &gr.LoserID, &gr.IsDraw, &gr.EndedBy, &gr.DurationSecs, &gr.CreatedAt); err != nil {
		if isResultExists(err) {
			// The session already has its result: another finish path won.
			// The statement failed, so the caller's transaction is aborted;
			// every finish path rolls back on this error. Matching the
			// constraint error, not ON CONFLICT, keeps the insert working on a
			// database the migration has not reached yet.
			return GameResult{}, fmt.Errorf("CreateGameResult: %w", ErrSessionFinished)
		}
		return GameResult{}, fmt.Errorf("CreateGameResult insert result: %w", err)
	}
	gr.Team = in.result()

	for _, p := range params.Players {
		_, err := q.Exec(ctx,
			`INSERT INTO game_result_players (result_id, player_id, seat, outcome)
			 VALUES ($1, $2, $3, $4)`,
			gr.ID, p.PlayerID, p.Seat, p.Outcome,
		)
		if err != nil {
			return GameResult{}, fmt.Errorf("CreateGameResult insert player outcome: %w", err)
		}
	}

	if needsCommit {
		if err := ownTx.Commit(ctx); err != nil {
			return GameResult{}, fmt.Errorf("CreateGameResult commit: %w", err)
		}
	}
	return gr, nil
}

// isResultExists reports whether err is the unique violation of
// game_results_session_id_key: the session already has a result.
func isResultExists(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "game_results_session_id_key"
}

// teamColumns maps the nullable team_* columns of game_results. They are all
// NULL for competitive games and all set for cooperative ones.
type teamColumns struct {
	outcome  *string
	score    *int
	maxScore *int
}

func teamColumnsOf(t *TeamResult) teamColumns {
	if t == nil {
		return teamColumns{}
	}
	outcome, score, maxScore := t.Outcome, t.Score, t.MaxScore
	return teamColumns{outcome: &outcome, score: &score, maxScore: &maxScore}
}

func (c teamColumns) result() *TeamResult {
	if c.outcome == nil {
		return nil
	}
	t := &TeamResult{Outcome: *c.outcome}
	if c.score != nil {
		t.Score = *c.score
	}
	if c.maxScore != nil {
		t.MaxScore = *c.maxScore
	}
	return t
}

func (s *PGStore) GetPlayerStats(ctx context.Context, playerID uuid.UUID) (PlayerStats, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT
		     COUNT(*) FILTER (WHERE grp.outcome <> 'aborted')                AS total,
		     COUNT(*) FILTER (WHERE grp.outcome = 'win' AND NOT gs.solo)     AS wins,
		     COUNT(*) FILTER (WHERE grp.outcome = 'loss' AND NOT gs.solo)    AS losses,
		     COUNT(*) FILTER (WHERE grp.outcome = 'draw' AND NOT gs.solo)    AS draws,
		     COUNT(*) FILTER (WHERE grp.outcome = 'forfeit' AND NOT gs.solo) AS forfeits
		 FROM game_result_players grp
		 JOIN game_results gr ON gr.id = grp.result_id
		 JOIN game_sessions gs ON gs.id = gr.session_id
		 WHERE grp.player_id = $1`,
		playerID,
	)
	var ps PlayerStats
	ps.PlayerID = playerID
	if err := row.Scan(&ps.TotalGames, &ps.Wins, &ps.Losses, &ps.Draws, &ps.Forfeits); err != nil {
		return PlayerStats{}, fmt.Errorf("GetPlayerStats: %w", err)
	}
	return ps, nil
}

// ListPlayerGameStats computes each game's totals and win streaks in one
// query. Streaks use gaps and islands: within a game, the row number over all
// competitive results minus the row number among wins is constant across a
// run of consecutive wins, so grouping wins by it yields each run. The
// current streak is the run that holds the newest competitive result. Solo
// runs count in played, solo and best_solo_score only: a solo surrender
// (forfeit) is not a decided table game.
func (s *PGStore) ListPlayerGameStats(ctx context.Context, playerID uuid.UUID) ([]PlayerGameStats, error) {
	rows, err := s.pool.Query(ctx, `
		WITH results AS (
		    SELECT gr.game_id, grp.outcome, gr.created_at, gr.id, gs.solo, gr.team_score
		    FROM game_result_players grp
		    JOIN game_results gr ON gr.id = grp.result_id
		    JOIN game_sessions gs ON gs.id = gr.session_id
		    WHERE grp.player_id = $1 AND grp.outcome <> 'aborted'
		),
		competitive AS (
		    SELECT game_id, outcome,
		           ROW_NUMBER() OVER (PARTITION BY game_id ORDER BY created_at DESC, id DESC) AS recency,
		           ROW_NUMBER() OVER (PARTITION BY game_id ORDER BY created_at, id)
		             - ROW_NUMBER() OVER (PARTITION BY game_id, outcome = 'win' ORDER BY created_at, id) AS island
		    FROM results
		    WHERE outcome <> 'cooperative' AND NOT solo
		),
		streaks AS (
		    SELECT game_id, COUNT(*) AS len, MIN(recency) AS newest
		    FROM competitive
		    WHERE outcome = 'win'
		    GROUP BY game_id, island
		),
		totals AS (
		    SELECT game_id,
		           COUNT(*)                                                      AS played,
		           COUNT(*) FILTER (WHERE outcome = 'win' AND NOT solo)          AS wins,
		           COUNT(*) FILTER (WHERE outcome = 'loss' AND NOT solo)         AS losses,
		           COUNT(*) FILTER (WHERE outcome = 'draw' AND NOT solo)         AS draws,
		           COUNT(*) FILTER (WHERE outcome = 'forfeit' AND NOT solo)      AS forfeits,
		           COUNT(*) FILTER (WHERE outcome = 'cooperative' AND NOT solo)  AS cooperative,
		           COUNT(*) FILTER (WHERE solo)                                  AS solo,
		           MAX(team_score) FILTER (WHERE solo)                           AS best_solo_score
		    FROM results
		    GROUP BY game_id
		)
		SELECT t.game_id, t.played, t.wins, t.losses, t.draws, t.forfeits, t.cooperative,
		       t.solo, t.best_solo_score,
		       COALESCE(MAX(st.len) FILTER (WHERE st.newest = 1), 0) AS current_streak,
		       COALESCE(MAX(st.len), 0)                               AS best_streak
		FROM totals t
		LEFT JOIN streaks st ON st.game_id = t.game_id
		GROUP BY t.game_id, t.played, t.wins, t.losses, t.draws, t.forfeits, t.cooperative,
		         t.solo, t.best_solo_score
		ORDER BY t.played DESC, t.game_id`,
		playerID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListPlayerGameStats: %w", err)
	}
	defer rows.Close()
	out := []PlayerGameStats{}
	for rows.Next() {
		var g PlayerGameStats
		if err := rows.Scan(&g.GameID, &g.GamesPlayed, &g.Wins, &g.Losses, &g.Draws, &g.Forfeits,
			&g.Cooperative, &g.Solo, &g.BestSoloScore, &g.CurrentStreak, &g.BestStreak); err != nil {
			return nil, fmt.Errorf("ListPlayerGameStats: scan: %w", err)
		}
		if decided := g.Wins + g.Losses + g.Draws + g.Forfeits; decided > 0 {
			rate := float64(g.Wins) / float64(decided)
			g.WinRate = &rate
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListPlayerGameStats: %w", err)
	}
	return out, nil
}

func (s *PGStore) ListPlayerHistory(ctx context.Context, playerID uuid.UUID, limit, offset int) ([]GameResult, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT gr.id, gr.session_id, gr.game_id, gr.winner_id, gr.loser_id, gr.is_draw,
		        gr.ended_by, gr.duration_secs, gr.created_at,
		        gr.team_outcome, gr.team_score, gr.team_max_score
		 FROM game_results gr
		 JOIN game_result_players grp ON grp.result_id = gr.id
		 WHERE grp.player_id = $1
		 ORDER BY gr.created_at DESC
		 LIMIT $2 OFFSET $3`,
		playerID, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("ListPlayerHistory: %w", err)
	}
	defer rows.Close()

	results := []GameResult{}
	for rows.Next() {
		var gr GameResult
		var team teamColumns
		if err := rows.Scan(&gr.ID, &gr.SessionID, &gr.GameID, &gr.WinnerID, &gr.LoserID, &gr.IsDraw, &gr.EndedBy, &gr.DurationSecs, &gr.CreatedAt,
			&team.outcome, &team.score, &team.maxScore); err != nil {
			return nil, fmt.Errorf("ListPlayerHistory scan: %w", err)
		}
		gr.Team = team.result()
		results = append(results, gr)
	}
	return results, rows.Err()
}

func (s *PGStore) ListPlayerMatches(ctx context.Context, playerID uuid.UUID, limit, offset int) ([]MatchHistoryEntry, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT gr.id, gr.session_id, gr.game_id, grp.outcome,
		        gr.ended_by, gr.duration_secs, gr.created_at,
		        op.id, op.username, op.is_bot, op.bot_profile,
		        gr.team_outcome, gr.team_score, gr.team_max_score, gs.solo
		 FROM game_results gr
		 JOIN game_result_players grp ON grp.result_id = gr.id
		 JOIN game_sessions gs ON gs.id = gr.session_id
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
		playerID, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("ListPlayerMatches: %w", err)
	}
	defer rows.Close()

	entries := []MatchHistoryEntry{}
	for rows.Next() {
		var e MatchHistoryEntry
		var team teamColumns
		if err := rows.Scan(
			&e.ID, &e.SessionID, &e.GameID, &e.Outcome, &e.EndedBy, &e.DurationSecs, &e.CreatedAt,
			&e.OpponentID, &e.OpponentUsername, &e.OpponentIsBot, &e.OpponentBotProfile,
			&team.outcome, &team.score, &team.maxScore, &e.Solo,
		); err != nil {
			return nil, fmt.Errorf("ListPlayerMatches scan: %w", err)
		}
		e.Team = team.result()
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (s *PGStore) CountPlayerMatches(ctx context.Context, playerID uuid.UUID) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM game_result_players WHERE player_id = $1`,
		playerID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountPlayerMatches: %w", err)
	}
	return count, nil
}

// --- Rematch -----------------------------------------------------------------

func (s *PGStore) UpsertRematchVote(ctx context.Context, sessionID, playerID uuid.UUID) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO rematch_votes (session_id, player_id)
		 VALUES ($1, $2)
		 ON CONFLICT (session_id, player_id) DO NOTHING`,
		sessionID, playerID,
	)
	if err != nil {
		return fmt.Errorf("UpsertRematchVote: %w", err)
	}
	return nil
}

func (s *PGStore) ListRematchVotes(ctx context.Context, sessionID uuid.UUID) ([]RematchVote, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT session_id, player_id, voted_at FROM rematch_votes WHERE session_id = $1`,
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("ListRematchVotes: %w", err)
	}
	defer rows.Close()

	votes := []RematchVote{}
	for rows.Next() {
		var v RematchVote
		if err := rows.Scan(&v.SessionID, &v.PlayerID, &v.VotedAt); err != nil {
			return nil, fmt.Errorf("ListRematchVotes scan: %w", err)
		}
		votes = append(votes, v)
	}
	return votes, rows.Err()
}

// DeleteRematchVotes takes the session row lock before deleting, so two
// concurrent calls run one after the other: the second waits, then finds the
// votes gone. Without it each could lock a different vote row first, split
// the votes between them (both seeing a non-zero count) or deadlock.
func (s *PGStore) DeleteRematchVotes(ctx context.Context, sessionID uuid.UUID) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("DeleteRematchVotes begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`SELECT 1 FROM game_sessions WHERE id = $1 FOR UPDATE`, sessionID,
	); err != nil {
		return 0, fmt.Errorf("DeleteRematchVotes lock session: %w", err)
	}
	tag, err := tx.Exec(ctx,
		`DELETE FROM rematch_votes WHERE session_id = $1`,
		sessionID,
	)
	if err != nil {
		return 0, fmt.Errorf("DeleteRematchVotes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("DeleteRematchVotes commit: %w", err)
	}
	return tag.RowsAffected(), nil
}

// --- Admin stats -------------------------------------------------------------

func (s *PGStore) CountActiveRooms(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM rooms
		 WHERE status IN ('waiting', 'in_progress') AND deleted_at IS NULL`,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountActiveRooms: %w", err)
	}
	return count, nil
}

func (s *PGStore) CountActiveSessions(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM game_sessions
		 WHERE finished_at IS NULL AND deleted_at IS NULL`,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountActiveSessions: %w", err)
	}
	return count, nil
}

func (s *PGStore) CountTotalPlayers(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM players WHERE deleted_at IS NULL AND is_bot = FALSE`,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountTotalPlayers: %w", err)
	}
	return count, nil
}

func (s *PGStore) CountSessionsToday(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM game_sessions
		 WHERE started_at >= CURRENT_DATE AND deleted_at IS NULL`,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("CountSessionsToday: %w", err)
	}
	return count, nil
}

// --- Cleanup -----------------------------------------------------------------

// RankedRoomStartGrace is how long a ranked room may stay in waiting state
// without a session before the reaper treats it as orphaned. match-service
// creates the room and starts its session back to back, so a ranked room
// that never got a session means StartSession failed. Its players are
// already back in the queue, and the room would otherwise keep them "busy".
const RankedRoomStartGrace = 2 * time.Minute

// CleanupOrphanRooms hard-deletes waiting rooms with 0 players that haven't
// been updated in waitingMaxAge, hard-deletes ranked waiting rooms whose
// session never started within RankedRoomStartGrace, and soft-deletes
// finished rooms older than finishedMaxAge. Returns total rows affected.
func (s *PGStore) CleanupOrphanRooms(ctx context.Context, waitingMaxAge, finishedMaxAge time.Duration) (int, error) {
	// 1. Hard-delete empty waiting rooms older than threshold.
	res1, err := s.pool.Exec(ctx,
		`DELETE FROM rooms
		 WHERE status = 'waiting'
		   AND deleted_at IS NULL
		   AND updated_at < NOW() - $1::interval
		   AND id NOT IN (SELECT DISTINCT room_id FROM room_players)`,
		waitingMaxAge,
	)
	if err != nil {
		return 0, fmt.Errorf("CleanupOrphanRooms (waiting): %w", err)
	}

	// 2. Hard-delete ranked rooms whose session never started.
	ranked, err := s.deleteUnstartedRankedRooms(ctx, RankedRoomStartGrace, nil, nil)
	if err != nil {
		return int(res1.RowsAffected()), fmt.Errorf("CleanupOrphanRooms (ranked): %w", err)
	}
	cleaned := res1.RowsAffected() + ranked

	// 3. Soft-delete finished rooms older than threshold.
	res2, err := s.pool.Exec(ctx,
		`UPDATE rooms SET deleted_at = NOW()
		 WHERE status = 'finished'
		   AND deleted_at IS NULL
		   AND updated_at < NOW() - $1::interval`,
		finishedMaxAge,
	)
	if err != nil {
		return int(cleaned), fmt.Errorf("CleanupOrphanRooms (finished): %w", err)
	}

	return int(cleaned + res2.RowsAffected()), nil
}

// DeleteUnstartedRankedRooms deletes ranked waiting rooms without a session,
// older than olderThan, that any of playerIDs sits in.
func (s *PGStore) DeleteUnstartedRankedRooms(ctx context.Context, playerIDs []uuid.UUID, olderThan time.Duration) (int, error) {
	n, err := s.deleteUnstartedRankedRooms(ctx, olderThan, playerIDs, nil)
	if err != nil {
		return 0, fmt.Errorf("DeleteUnstartedRankedRooms: %w", err)
	}
	return int(n), nil
}

// CancelUnstartedRankedRoom deletes roomID if it is a ranked room still
// waiting with no session, whatever its age.
func (s *PGStore) CancelUnstartedRankedRoom(ctx context.Context, roomID uuid.UUID) (bool, error) {
	n, err := s.deleteUnstartedRankedRooms(ctx, 0, nil, &roomID)
	if err != nil {
		// A session inserted concurrently, not yet visible to the NOT EXISTS
		// check, makes the delete fail on the game_sessions foreign key once
		// it commits. The session won: the room is started, nothing to cancel.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return false, nil
		}
		return false, fmt.Errorf("CancelUnstartedRankedRoom: %w", err)
	}
	return n > 0, nil
}

// deleteUnstartedRankedRooms deletes ranked rooms still waiting with no
// session after olderThan. A nil playerIDs means rooms of any player, and a
// nil roomID rooms with any id.
func (s *PGStore) deleteUnstartedRankedRooms(ctx context.Context, olderThan time.Duration, playerIDs []uuid.UUID, roomID *uuid.UUID) (int64, error) {
	res, err := s.db().Exec(ctx,
		`DELETE FROM rooms r
		 WHERE r.status = 'waiting'
		   AND r.deleted_at IS NULL
		   AND r.created_at < NOW() - $1::interval
		   AND EXISTS (
		       SELECT 1 FROM room_settings rs
		       WHERE rs.room_id = r.id AND rs.key = 'session_mode' AND rs.value = $2)
		   AND NOT EXISTS (SELECT 1 FROM game_sessions gs WHERE gs.room_id = r.id)
		   AND ($3::uuid[] IS NULL OR EXISTS (
		       SELECT 1 FROM room_players rp
		       WHERE rp.room_id = r.id AND rp.player_id = ANY($3::uuid[])))
		   AND ($4::uuid IS NULL OR r.id = $4::uuid)`,
		olderThan, string(SessionModeRanked), playerIDs, roomID,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// --- Helpers -----------------------------------------------------------------

type scanner interface {
	Scan(dest ...any) error
}

func scanPlayer(row scanner) (Player, error) {
	var p Player
	if err := row.Scan(&p.ID, &p.Username, &p.AvatarURL, &p.Role, &p.IsBot, &p.BotProfile, &p.CreatedAt, &p.DeletedAt); err != nil {
		return Player{}, fmt.Errorf("scanPlayer: %w", err)
	}
	return p, nil
}

func scanRoom(row scanner) (Room, error) {
	var r Room
	if err := row.Scan(
		&r.ID, &r.Code, &r.GameID, &r.OwnerID, &r.Status, &r.MaxPlayers,
		&r.TurnTimeoutSecs, &r.CreatedAt, &r.UpdatedAt, &r.DeletedAt,
	); err != nil {
		return Room{}, fmt.Errorf("scanRoom: %w", err)
	}
	return r, nil
}

// scanSession scans all columns of game_sessions into a GameSession.
// All queries against game_sessions must select columns in this exact order:
//
//	id, room_id, game_id, name, state, mode, move_count,
//	suspend_count, suspended_at, suspended_reason,   ready_players,
//	turn_timeout_secs, last_move_at, started_at, finished_at, deleted_at, solo
func scanSession(row scanner) (GameSession, error) {
	var gs GameSession
	if err := row.Scan(
		&gs.ID, &gs.RoomID, &gs.GameID, &gs.Name, &gs.State, &gs.Mode,
		&gs.MoveCount, &gs.SuspendCount, &gs.SuspendedAt, &gs.SuspendedReason,
		&gs.ReadyPlayers,
		&gs.TurnTimeoutSecs, &gs.LastMoveAt, &gs.StartedAt, &gs.FinishedAt, &gs.DeletedAt,
		&gs.Solo,
	); err != nil {
		return GameSession{}, fmt.Errorf("scanSession: %w", err)
	}
	return gs, nil
}
