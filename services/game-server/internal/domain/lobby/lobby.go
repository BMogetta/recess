package lobby

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/recess/game-server/internal/domain/engine"
	"github.com/recess/game-server/internal/platform/store"
	"github.com/recess/shared/avatar"
	"github.com/recess/shared/platform/randutil"
)

var (
	ErrRoomNotFound      = errors.New("room not found")
	ErrRoomFull          = errors.New("room is full")
	ErrRoomNotWaiting    = errors.New("room is not in waiting state")
	ErrNotEnoughPlayer   = errors.New("not enough players to start")
	ErrNotOwner          = errors.New("only the room owner can start the game")
	ErrAlreadyInRoom     = errors.New("player is already in the room")
	ErrPlayerBusy        = errors.New("player is already in an active room or game")
	ErrGameNotFound      = errors.New("game not found")
	ErrUnknownSetting    = errors.New("unknown setting key")
	ErrInvalidSettingVal = errors.New("invalid setting value")
	// ErrCooperativeRanked is returned when a cooperative game is asked to
	// run in ranked mode. Ranked play pairs two opponents by MMR; a
	// cooperative team has no opponent and is never rated.
	ErrCooperativeRanked = errors.New("cooperative games cannot be played ranked")
	// ErrNotRematch is returned when StartRematch is asked to start a
	// ranked game or the first game of a room: it only starts the next
	// casual game of a room that has finished one.
	ErrNotRematch = errors.New("not a casual rematch")
	// ErrSoloNotSupported is returned when a solo room is asked for a game
	// that does not implement engine.SoloGame.
	ErrSoloNotSupported = errors.New("game cannot be played solo")
	// ErrSoloRanked is returned when a solo room is asked to start in ranked
	// mode. A solo run has no opponent and is never rated.
	ErrSoloRanked = errors.New("solo sessions cannot be played ranked")
	// ErrGameAlreadyStarted is returned by StartGame and StartRematch when
	// the room's game is already running: the room is in progress, or
	// another start created the room's active session first (the database
	// allows one per room). It wraps ErrRoomNotWaiting, since the room is no
	// longer waiting either way.
	ErrGameAlreadyStarted = fmt.Errorf("game already started: %w", ErrRoomNotWaiting)
	// ErrRankedRoom is returned when a ranked room is asked to start
	// anything but a ranked session. Only match-service starts a ranked
	// room (gRPC StartSession); an owner or rematch start would turn the
	// match into an unrated casual game.
	ErrRankedRoom = errors.New("ranked rooms are started by matchmaking")
)

// RoomViewPlayer combines full player data with room-specific metadata.
type RoomViewPlayer struct {
	store.Player
	Seat     int       `json:"seat"`
	JoinedAt time.Time `json:"joined_at"`
	// Avatar comes from user-service. It is absent when user-service could
	// not be reached; clients then show the default for the player id.
	Avatar *avatar.Spec `json:"avatar,omitempty"`
	// Withdrawn marks a player who surrendered the room's current session
	// (running, or the last finished one) and left it while the others
	// played on. The seat stays for the session's result until a rematch
	// frees it, but the player is no longer in the room: clients show them
	// the game as a spectator.
	Withdrawn bool `json:"withdrawn,omitempty"`
}

// AvatarLookup returns avatar specs keyed by player id, in one call to
// user-service for the whole list.
type AvatarLookup func(ctx context.Context, playerIDs []string) (map[string]avatar.Spec, error)

// RoomView is the full state of a room as seen by clients.
type RoomView struct {
	Room            store.Room        `json:"room"`
	Players         []RoomViewPlayer  `json:"players"`
	Settings        map[string]string `json:"settings"`
	ActiveSessionID string            `json:"active_session_id,omitempty"`
}

// isPrivate reports whether the room is joined only by code.
func (v RoomView) isPrivate() bool { return v.Settings["room_visibility"] == "private" }

// ForViewer returns the view as viewerID may see it: a private room's join
// code only reaches its owner and its seated players. Everyone else (a
// spectator, a player who opened the room from a list) gets no code.
func (v RoomView) ForViewer(viewerID uuid.UUID) RoomView {
	if !v.isPrivate() || v.Room.OwnerID == viewerID {
		return v
	}
	for _, p := range v.Players {
		if p.ID == viewerID {
			return v
		}
	}
	return v.WithoutPrivateCode()
}

// WithoutPrivateCode returns the view without a private room's join code,
// for audiences that are not known to be members (room broadcasts, lists).
func (v RoomView) WithoutPrivateCode() RoomView {
	if v.isPrivate() {
		v.Room.Code = ""
	}
	return v
}

// GameRegistry is a read-only view of the game plugin registry.
type GameRegistry interface {
	Get(id string) (engine.Game, error)
}

// Service contains all lobby operations.
type Service struct {
	store    store.Store
	registry GameRegistry
	avatars  AvatarLookup
	friends  FriendLookup
}

// Option configures a Service.
type Option func(*Service)

// WithAvatars makes room views carry each player's avatar. Without it (or
// when the lookup fails) room views have no avatars.
func WithAvatars(lookup AvatarLookup) Option {
	return func(s *Service) { s.avatars = lookup }
}

// New creates a new lobby Service.
func New(s store.Store, registry GameRegistry, opts ...Option) *Service {
	svc := &Service{store: s, registry: registry}
	for _, opt := range opts {
		opt(svc)
	}
	return svc
}

// CreateRoom creates a new room and adds the owner as the first player.
// Rejects players who are already in an active room or game session.
func (svc *Service) CreateRoom(ctx context.Context, gameID string, ownerID uuid.UUID, turnTimeoutSecs *int) (RoomView, error) {
	return svc.createRoom(ctx, gameID, ownerID, turnTimeoutSecs, roomKindCasual)
}

// CreateSoloRoom creates a solo room for the owner: one seat
// (max_players 1), so nobody can join it and no bot can take a seat, left
// out of the open rooms list, private and without spectators by default
// (the owner may still open both). Returns ErrSoloNotSupported for a game
// that does not implement engine.SoloGame. A solo session has no turn
// timer, so the room takes no turn timeout.
func (svc *Service) CreateSoloRoom(ctx context.Context, gameID string, ownerID uuid.UUID) (RoomView, error) {
	return svc.createRoom(ctx, gameID, ownerID, nil, roomKindSolo)
}

// CreateRankedRoom creates the room of a ranked match for ownerID, with the
// session_mode ranked setting stored in the same transaction as the room, so
// the room is marked from its first moment: it never shows in the open rooms
// list and starts only ranked (StartGame with SessionModeRanked, which
// match-service calls through gRPC StartSession).
func (svc *Service) CreateRankedRoom(ctx context.Context, gameID string, ownerID uuid.UUID) (RoomView, error) {
	return svc.createRoom(ctx, gameID, ownerID, nil, roomKindRanked)
}

// roomKind selects the defaults createRoom applies on top of the game's.
type roomKind int

const (
	roomKindCasual roomKind = iota
	roomKindSolo
	roomKindRanked
)

func (svc *Service) createRoom(ctx context.Context, gameID string, ownerID uuid.UUID, turnTimeoutSecs *int, kind roomKind) (RoomView, error) {
	solo := kind == roomKindSolo
	busy, err := svc.store.IsPlayerInActiveRoom(ctx, ownerID)
	if err != nil {
		return RoomView{}, fmt.Errorf("CreateRoom: check busy: %w", err)
	}
	if busy {
		return RoomView{}, ErrPlayerBusy
	}

	game, err := svc.registry.Get(gameID)
	if err != nil {
		return RoomView{}, ErrGameNotFound
	}
	if solo && !engine.SupportsSolo(game) {
		return RoomView{}, fmt.Errorf("%w: %s", ErrSoloNotSupported, gameID)
	}

	code, err := generateRoomCode()
	if err != nil {
		return RoomView{}, fmt.Errorf("CreateRoom: generate code: %w", err)
	}

	maxPlayers := game.MaxPlayers()
	settings := buildDefaultSettings(game)
	if solo {
		maxPlayers = 1
		settings["room_visibility"] = "private"
		settings["allow_spectators"] = "no"
	}
	if kind == roomKindRanked {
		settings[store.RankedRoomSetting] = string(store.SessionModeRanked)
	}

	room, err := svc.store.CreateRoom(ctx, store.CreateRoomParams{
		Code:            code,
		GameID:          gameID,
		OwnerID:         ownerID,
		MaxPlayers:      maxPlayers,
		TurnTimeoutSecs: turnTimeoutSecs,
		DefaultSettings: settings,
	})
	if err != nil {
		return RoomView{}, fmt.Errorf("CreateRoom: %w", err)
	}

	if err := svc.store.AddPlayerToRoom(ctx, room.ID, ownerID, 0); err != nil {
		return RoomView{}, fmt.Errorf("CreateRoom: add owner: %w", err)
	}

	return svc.getRoomView(ctx, room)
}

// JoinRoom adds a player to an existing room by join code.
func (svc *Service) JoinRoom(ctx context.Context, code string, playerID uuid.UUID) (RoomView, error) {
	room, err := svc.store.GetRoomByCode(ctx, strings.ToUpper(code))
	if err != nil {
		return RoomView{}, ErrRoomNotFound
	}

	if room.Status != store.RoomStatusWaiting {
		return RoomView{}, ErrRoomNotWaiting
	}

	busy, err := svc.store.IsPlayerInActiveRoom(ctx, playerID)
	if err != nil {
		return RoomView{}, fmt.Errorf("JoinRoom: check busy: %w", err)
	}
	if busy {
		return RoomView{}, ErrPlayerBusy
	}

	// Status, capacity and the seat are decided under a lock on the room, so
	// concurrent joins cannot overfill it or share a seat.
	if _, err := svc.store.AddPlayerToRoomNextSeat(ctx, room.ID, playerID); err != nil {
		return RoomView{}, mapSeatError("JoinRoom", err)
	}

	return svc.getRoomView(ctx, room)
}

// mapSeatError translates AddPlayerToRoomNextSeat errors to lobby errors.
func mapSeatError(op string, err error) error {
	switch {
	case errors.Is(err, store.ErrSeatRoomNotFound):
		return ErrRoomNotFound
	case errors.Is(err, store.ErrSeatRoomNotWaiting):
		return ErrRoomNotWaiting
	case errors.Is(err, store.ErrSeatAlreadyInRoom):
		return ErrAlreadyInRoom
	case errors.Is(err, store.ErrSeatRoomFull):
		return ErrRoomFull
	default:
		return fmt.Errorf("%s: add player: %w", op, err)
	}
}

// LeaveResult is returned by LeaveRoom.
type LeaveResult struct {
	NewOwnerID *uuid.UUID
	RoomClosed bool
}

// LeaveRoom removes a player from a room and handles ownership transfer or closure.
func (svc *Service) LeaveRoom(ctx context.Context, roomID, playerID uuid.UUID) (LeaveResult, error) {
	room, err := svc.store.GetRoom(ctx, roomID)
	if err != nil {
		return LeaveResult{}, ErrRoomNotFound
	}

	if room.Status != store.RoomStatusWaiting {
		return LeaveResult{}, ErrRoomNotWaiting
	}

	if err := svc.store.RemovePlayerFromRoom(ctx, roomID, playerID); err != nil {
		return LeaveResult{}, fmt.Errorf("LeaveRoom: remove player: %w", err)
	}

	remaining, err := svc.store.ListRoomPlayers(ctx, roomID)
	if err != nil {
		return LeaveResult{}, fmt.Errorf("LeaveRoom: list remaining: %w", err)
	}

	// Bots cannot start, configure or leave a room, so they never count as
	// staying: a room left with only bots would linger in the lobby forever.
	humans := make([]store.RoomPlayer, 0, len(remaining))
	for _, rp := range remaining {
		// An occupant that cannot be read (a deleted account) counts as
		// staying, as before bots were told apart: the leave already
		// happened and must not fail on it.
		if p, err := svc.store.GetPlayer(ctx, rp.PlayerID); err != nil || !p.IsBot {
			humans = append(humans, rp)
		}
	}

	// No human left: close the room.
	if len(humans) == 0 {
		if err := svc.store.DeleteRoom(ctx, roomID); err != nil {
			return LeaveResult{}, fmt.Errorf("LeaveRoom: delete room: %w", err)
		}
		return LeaveResult{RoomClosed: true}, nil
	}

	// Owner left: transfer ownership to the first remaining human.
	if room.OwnerID == playerID {
		newOwner := humans[0]
		if err := svc.store.UpdateRoomOwner(ctx, roomID, newOwner.PlayerID); err != nil {
			return LeaveResult{}, fmt.Errorf("LeaveRoom: transfer ownership: %w", err)
		}
		return LeaveResult{NewOwnerID: &newOwner.PlayerID}, nil
	}

	return LeaveResult{}, nil
}

// UpdateRoomSetting updates a single setting for a room.
// Only the room owner can update settings, and only while the room is waiting.
func (svc *Service) UpdateRoomSetting(ctx context.Context, roomID, requesterID uuid.UUID, key, value string) error {
	room, err := svc.store.GetRoom(ctx, roomID)
	if err != nil {
		return ErrRoomNotFound
	}
	if room.Status != store.RoomStatusWaiting {
		return ErrRoomNotWaiting
	}
	if room.OwnerID != requesterID {
		return ErrNotOwner
	}

	game, err := svc.registry.Get(room.GameID)
	if err != nil {
		return ErrGameNotFound
	}

	if err := validateSetting(key, value, game); err != nil {
		return err
	}

	return svc.store.SetRoomSetting(ctx, roomID, key, value)
}

// CheckRankable returns ErrGameNotFound for an unknown game and
// ErrCooperativeRanked for a cooperative one, nil when gameID can be played
// ranked.
func (svc *Service) CheckRankable(gameID string) error {
	game, err := svc.registry.Get(gameID)
	if err != nil {
		return ErrGameNotFound
	}
	if engine.IsCooperative(game) {
		return fmt.Errorf("%w: %s", ErrCooperativeRanked, gameID)
	}
	return nil
}

// StartGame transitions the room to in_progress and creates a game session.
// Only the room owner can start, and the minimum player count must be met.
// The first mover is resolved from the room's settings. For rematches (rooms
// with at least one finished session), rematch_first_mover_policy is used
// instead of first_mover_policy.
func (svc *Service) StartGame(ctx context.Context, roomID, requesterID uuid.UUID, mode store.SessionMode) (store.GameSession, error) {
	room, err := svc.store.GetRoom(ctx, roomID)
	if err != nil {
		return store.GameSession{}, ErrRoomNotFound
	}
	if err := checkStartable(room); err != nil {
		return store.GameSession{}, err
	}
	if room.OwnerID != requesterID {
		return store.GameSession{}, ErrNotOwner
	}
	return svc.startGame(ctx, room, mode, false)
}

// StartRematch starts the next casual game of a room whose players all voted
// for a rematch. It acts for the room, not for a player, so it has no owner
// check: the caller is the request that won the rematch claim in
// runtime.Service.VoteRematch, whoever cast that last vote. It never starts
// a ranked game or a room's first game (ErrNotRematch), so it gives no player
// a way around the owner-only StartGame. Call it only after VoteRematch
// reported the claim as won: nothing here checks that the players voted.
func (svc *Service) StartRematch(ctx context.Context, roomID uuid.UUID, mode store.SessionMode) (store.GameSession, error) {
	if mode == store.SessionModeRanked {
		return store.GameSession{}, ErrNotRematch
	}
	room, err := svc.store.GetRoom(ctx, roomID)
	if err != nil {
		return store.GameSession{}, ErrRoomNotFound
	}
	if err := checkStartable(room); err != nil {
		return store.GameSession{}, err
	}
	return svc.startGame(ctx, room, mode, true)
}

// checkStartable returns nil for a waiting room, ErrGameAlreadyStarted for a
// room whose game is running and ErrRoomNotWaiting otherwise.
func checkStartable(room store.Room) error {
	switch room.Status {
	case store.RoomStatusWaiting:
		return nil
	case store.RoomStatusInProgress:
		return ErrGameAlreadyStarted
	default:
		return ErrRoomNotWaiting
	}
}

// startGame creates the session of a waiting room once the caller is
// authorized. rematchOnly refuses a room with no finished session.
func (svc *Service) startGame(ctx context.Context, room store.Room, mode store.SessionMode, rematchOnly bool) (store.GameSession, error) {
	roomID := room.ID
	settings, err := svc.store.GetRoomSettings(ctx, roomID)
	if err != nil {
		return store.GameSession{}, fmt.Errorf("StartGame: get settings: %w", err)
	}
	// First, so an owner Start of a ranked room is refused as such and not
	// for some other reason (players missing, rematch rules).
	if settings[store.RankedRoomSetting] == string(store.SessionModeRanked) && mode != store.SessionModeRanked {
		return store.GameSession{}, ErrRankedRoom
	}

	roomPlayers, err := svc.store.ListRoomPlayers(ctx, roomID)
	if err != nil {
		return store.GameSession{}, fmt.Errorf("StartGame: list players: %w", err)
	}

	game, err := svc.registry.Get(room.GameID)
	if err != nil {
		return store.GameSession{}, ErrGameNotFound
	}

	// A solo room (one seat) of a game that plays solo starts a solo
	// session with its one player. Any other room is a table and needs the
	// game's minimum.
	solo := isSoloRoom(room, game)
	if mode == store.SessionModeRanked && solo {
		return store.GameSession{}, fmt.Errorf("%w: %s", ErrSoloRanked, room.GameID)
	}
	switch {
	case solo && len(roomPlayers) != 1:
		return store.GameSession{}, ErrNotEnoughPlayer
	case !solo && len(roomPlayers) < game.MinPlayers():
		return store.GameSession{}, ErrNotEnoughPlayer
	}
	if mode == store.SessionModeRanked && engine.IsCooperative(game) {
		return store.GameSession{}, fmt.Errorf("%w: %s", ErrCooperativeRanked, room.GameID)
	}

	// A solo session has no turn timer: nobody waits on the player.
	var effectiveTimeout *int
	if !solo {
		effectiveTimeout, err = svc.resolveTimeout(ctx, room)
		if err != nil {
			return store.GameSession{}, fmt.Errorf("StartGame: resolve timeout: %w", err)
		}
	}

	// Seats can have gaps: a player who left a waiting room, or a withdrawn
	// player whose seat a rematch freed. From here on a seat is the player's
	// position at the table, so the engine slice and the first mover
	// policies index it without holes.
	roomPlayers = denseSeats(roomPlayers)

	// Build the engine player slice ordered by seat.
	enginePlayers := make([]engine.Player, len(roomPlayers))
	for _, rp := range roomPlayers {
		p, err := svc.store.GetPlayer(ctx, rp.PlayerID)
		if err != nil {
			return store.GameSession{}, fmt.Errorf("StartGame: get player: %w", err)
		}
		enginePlayers[rp.Seat] = engine.Player{
			ID:       engine.PlayerID(p.ID.String()),
			Username: p.Username,
		}
	}

	// Detect whether this is a rematch (at least one finished session exists).
	// If so, use rematch_first_mover_policy instead of first_mover_policy.
	finishedCount, err := svc.store.CountFinishedSessions(ctx, roomID)
	if err != nil {
		return store.GameSession{}, fmt.Errorf("StartGame: count finished sessions: %w", err)
	}
	if rematchOnly && finishedCount == 0 {
		return store.GameSession{}, ErrNotRematch
	}

	var firstSeat int
	if finishedCount > 0 {
		// Rematch — resolve using rematch_first_mover_policy.
		lastSession, err := svc.store.GetLastFinishedSession(ctx, roomID)
		if err != nil {
			return store.GameSession{}, fmt.Errorf("StartGame: get last session: %w", err)
		}
		lastResult, err := svc.store.GetGameResult(ctx, lastSession.ID)
		if err != nil {
			return store.GameSession{}, fmt.Errorf("StartGame: get last result: %w", err)
		}
		firstSeat, err = resolveRematchFirstMover(
			settings["rematch_first_mover_policy"],
			settings["first_mover_seat"],
			enginePlayers,
			roomPlayers,
			lastResult,
		)
		if err != nil {
			return store.GameSession{}, fmt.Errorf("StartGame: resolve rematch first mover: %w", err)
		}
	} else {
		// First game — resolve using first_mover_policy.
		firstSeat, err = resolveFirstMover(
			settings["first_mover_policy"],
			settings["first_mover_seat"],
			enginePlayers,
		)
		if err != nil {
			return store.GameSession{}, fmt.Errorf("StartGame: resolve first mover: %w", err)
		}
	}

	enginePlayers = rotatePlayers(enginePlayers, firstSeat)

	var initialState engine.GameState
	if si, ok := game.(engine.SettingsInitializer); ok {
		initialState, err = si.InitWithSettings(enginePlayers, settings)
	} else {
		initialState, err = game.Init(enginePlayers)
	}
	if err != nil {
		return store.GameSession{}, fmt.Errorf("StartGame: init game: %w", err)
	}

	stateJSON, err := json.Marshal(initialState)
	if err != nil {
		return store.GameSession{}, fmt.Errorf("StartGame: marshal state: %w", err)
	}

	// One transaction: a session row never exists for a room still marked
	// waiting, so a failed start leaves no orphan session behind. A ranked
	// start that failed on match-service's side relies on this when
	// CancelRankedRoom reports the session as started.
	var session store.GameSession
	err = svc.store.WithTx(ctx, func(tx store.Store) error {
		var err error
		if solo {
			session, err = tx.CreateSoloGameSession(ctx, roomID, room.GameID, stateJSON)
		} else {
			session, err = tx.CreateGameSession(ctx, roomID, room.GameID, stateJSON, effectiveTimeout, mode)
		}
		if errors.Is(err, store.ErrActiveSessionExists) {
			// Another start passed the waiting check at the same time and
			// inserted first: this one lost the race.
			return ErrGameAlreadyStarted
		}
		if err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		if err := tx.UpdateRoomStatus(ctx, roomID, store.RoomStatusInProgress); err != nil {
			return fmt.Errorf("update room status: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrGameAlreadyStarted) {
		return store.GameSession{}, ErrGameAlreadyStarted
	}
	if err != nil {
		return store.GameSession{}, fmt.Errorf("StartGame: %w", err)
	}

	return session, nil
}

// isSoloRoom reports whether room starts solo sessions: a room with one seat
// (CreateSoloRoom) of a game that implements engine.SoloGame.
func isSoloRoom(room store.Room, game engine.Game) bool {
	return room.MaxPlayers == 1 && engine.SupportsSolo(game)
}

// resolveTimeout returns the effective turn timeout for a session.
// If the room has a timeout set, it is clamped to the game's min/max.
// If the room has no timeout, the game's default is used.
func (svc *Service) resolveTimeout(ctx context.Context, room store.Room) (*int, error) {
	cfg, err := svc.store.GetGameConfig(ctx, room.GameID)
	if err != nil {
		return nil, err
	}

	var secs int
	if room.TurnTimeoutSecs != nil {
		secs = clamp(*room.TurnTimeoutSecs, cfg.MinTimeoutSecs, cfg.MaxTimeoutSecs)
	} else {
		secs = cfg.DefaultTimeoutSecs
	}

	return &secs, nil
}

// GetRoom returns the full view of a room by ID, join code included. Callers
// that serve it to a player pass it through RoomView.ForViewer.
func (svc *Service) GetRoom(ctx context.Context, roomID uuid.UUID) (RoomView, error) {
	room, err := svc.store.GetRoom(ctx, roomID)
	if err != nil {
		return RoomView{}, ErrRoomNotFound
	}
	return svc.getRoomView(ctx, room)
}

// ListWaitingRooms returns all rooms currently open for players to join.
// Private rooms (room_visibility = "private") are included in the list but
// have their Code field redacted — the frontend renders them with a lock icon
// and no direct-join button, requiring the player to know the code.
func (svc *Service) ListWaitingRooms(ctx context.Context, limit, offset int) ([]RoomView, int, error) {
	total, err := svc.store.CountWaitingRooms(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("ListWaitingRooms count: %w", err)
	}
	rooms, err := svc.store.ListWaitingRooms(ctx, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("ListWaitingRooms: %w", err)
	}

	views := make([]RoomView, 0, len(rooms))
	for _, r := range rooms {
		v, err := svc.buildRoomView(ctx, r)
		if err != nil {
			return nil, 0, err
		}
		// Redact the join code for private rooms so it never reaches
		// clients who haven't been given the code out-of-band.
		views = append(views, v.WithoutPrivateCode())
	}
	return views, total, nil
}

// getRoomView builds the view of one room, with avatars. ListWaitingRooms
// builds views without them: the lobby's room list shows no avatars, and
// fetching them per room would cost one user-service call per row.
func (svc *Service) getRoomView(ctx context.Context, room store.Room) (RoomView, error) {
	view, err := svc.buildRoomView(ctx, room)
	if err != nil {
		return RoomView{}, err
	}
	svc.attachAvatars(ctx, view.Players)
	return view, nil
}

// attachAvatars fills each player's avatar with one user-service call. On
// failure the players keep no avatar and the room is served anyway.
func (svc *Service) attachAvatars(ctx context.Context, players []RoomViewPlayer) {
	if svc.avatars == nil || len(players) == 0 {
		return
	}
	ids := make([]string, len(players))
	for i, p := range players {
		ids[i] = p.ID.String()
	}
	specs, err := svc.avatars(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "lobby: avatars unavailable, serving the room without them", "error", err)
		return
	}
	for i := range players {
		if spec, ok := specs[ids[i]]; ok {
			players[i].Avatar = &spec
		}
	}
}

func (svc *Service) buildRoomView(ctx context.Context, room store.Room) (RoomView, error) {
	roomPlayers, err := svc.store.ListRoomPlayers(ctx, room.ID)
	if err != nil {
		return RoomView{}, fmt.Errorf("getRoomView: list players: %w", err)
	}

	players := make([]RoomViewPlayer, 0, len(roomPlayers))
	for _, rp := range roomPlayers {
		p, err := svc.store.GetPlayer(ctx, rp.PlayerID)
		if err != nil {
			return RoomView{}, fmt.Errorf("getRoomView: get player %s: %w", rp.PlayerID, err)
		}
		players = append(players, RoomViewPlayer{
			Player:   p,
			Seat:     rp.Seat,
			JoinedAt: rp.JoinedAt,
		})
	}

	settings, err := svc.store.GetRoomSettings(ctx, room.ID)
	if err != nil {
		return RoomView{}, fmt.Errorf("getRoomView: get settings: %w", err)
	}

	view := RoomView{Room: room, Players: players, Settings: settings}

	// The session whose withdrawals mark players: the running one, or the
	// last finished one until a rematch claim frees those seats.
	var current *store.GameSession
	switch room.Status {
	case store.RoomStatusInProgress:
		if session, err := svc.store.GetActiveSessionByRoom(ctx, room.ID); err == nil {
			view.ActiveSessionID = session.ID.String()
			current = &session
		}
	case store.RoomStatusFinished:
		if session, err := svc.store.GetLastFinishedSession(ctx, room.ID); err == nil {
			current = &session
		}
	}
	if current != nil {
		withdrawn, err := svc.store.ListWithdrawals(ctx, current.ID)
		if err != nil {
			return RoomView{}, fmt.Errorf("getRoomView: list withdrawals: %w", err)
		}
		for i := range view.Players {
			view.Players[i].Withdrawn = slices.Contains(withdrawn, view.Players[i].ID)
		}
	}

	return view, nil
}

// --- Settings ----------------------------------------------------------------

// buildDefaultSettings merges the platform-level default settings with any
// game-specific settings declared by the game via LobbySettingsProvider.
// Game-specific settings take precedence on key collisions.
func buildDefaultSettings(game engine.Game) map[string]string {
	settings := engine.LobbySettingsFor(game)
	result := make(map[string]string, len(settings))
	for _, s := range settings {
		result[s.Key] = s.Default
	}
	return result
}

// validateSetting checks that key is known and value is valid for the given game.
// For first_mover_seat it also validates the upper bound against game.MaxPlayers()-1,
// since the descriptor intentionally omits Max — see engine/lobby_settings.go.
func validateSetting(key, value string, game engine.Game) error {
	settings := engine.LobbySettingsFor(game)

	for _, s := range settings {
		if s.Key != key {
			continue
		}

		switch s.Type {
		case engine.SettingTypeSelect:
			for _, opt := range s.Options {
				if opt.Value == value {
					return nil
				}
			}
			allowed := make([]string, len(s.Options))
			for i, o := range s.Options {
				allowed[i] = o.Value
			}
			return fmt.Errorf("%w: %q must be one of [%s]", ErrInvalidSettingVal, key, strings.Join(allowed, ", "))

		case engine.SettingTypeInt:
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("%w: %q must be an integer", ErrInvalidSettingVal, key)
			}
			if s.Min != nil && n < *s.Min {
				return fmt.Errorf("%w: %q must be >= %d", ErrInvalidSettingVal, key, *s.Min)
			}
			if s.Max != nil && n > *s.Max {
				return fmt.Errorf("%w: %q must be <= %d", ErrInvalidSettingVal, key, *s.Max)
			}
			// Special case: first_mover_seat upper bound is game.MaxPlayers()-1.
			if key == "first_mover_seat" {
				maxSeat := game.MaxPlayers() - 1
				if n > maxSeat {
					return fmt.Errorf("%w: %q must be <= %d for this game", ErrInvalidSettingVal, key, maxSeat)
				}
			}
			return nil
		}
	}

	return fmt.Errorf("%w: %q", ErrUnknownSetting, key)
}

// --- First mover resolution --------------------------------------------------

// resolveFirstMover returns the seat index of the player who should go first.
// Handles policies for the first game: random, fixed, game_default.
// Rematch policies are handled by resolveRematchFirstMover.
func resolveFirstMover(policy, fixedSeatStr string, players []engine.Player) (int, error) {
	switch policy {
	case "fixed":
		seat, err := strconv.Atoi(fixedSeatStr)
		if err != nil || seat < 0 || seat >= len(players) {
			// Malformed stored value — fall back to seat 0.
			return 0, nil
		}
		return seat, nil

	case "game_default":
		// The engine's Init already assigns who goes first; return 0 so the
		// player slice is not rotated.
		return 0, nil

	case "random":
		fallthrough
	default:
		return randutil.Intn(len(players))
	}
}

// resolveRematchFirstMover returns the seat index for a rematch game.
// Handles all rematch policies: random, fixed, game_default, winner_first, loser_first.
// winner_chooses and loser_chooses are not yet implemented and fall back to random.
//
// winner_first and loser_first read the single winner when the last result has
// one. A result with one loser and no single winner (engine.Result.LoserID)
// goes through oneLoserFirstMover. A draw falls back to random.
func resolveRematchFirstMover(
	policy string,
	fixedSeatStr string,
	enginePlayers []engine.Player,
	roomPlayers []store.RoomPlayer,
	lastResult store.GameResult,
) (int, error) {
	switch policy {
	case "winner_first", "loser_first":
		if lastResult.WinnerID == nil {
			if lastResult.LoserID != nil {
				if seat, ok := oneLoserFirstMover(policy, roomPlayers, *lastResult.LoserID); ok {
					return seat, nil
				}
			}
			return randutil.Intn(len(enginePlayers))
		}
		for _, rp := range roomPlayers {
			isWinner := rp.PlayerID == *lastResult.WinnerID
			if (policy == "winner_first" && isWinner) || (policy == "loser_first" && !isWinner) {
				return rp.Seat, nil
			}
		}
		return randutil.Intn(len(enginePlayers))

	case "winner_chooses", "loser_chooses":
		return randutil.Intn(len(enginePlayers))

	default:
		return resolveFirstMover(policy, fixedSeatStr, enginePlayers)
	}
}

// oneLoserFirstMover picks the first seat after a game with one loser and no
// single winner. loser_first starts with the loser. winner_first starts with
// the seat after the loser (wrapping past the last seat): every other player
// won, and the next seat is deterministic, so the same result always gives the
// same rematch order. ok is false when the loser is no longer seated, and the
// caller falls back to random.
func oneLoserFirstMover(policy string, roomPlayers []store.RoomPlayer, loserID uuid.UUID) (seat int, ok bool) {
	seated := slices.Clone(roomPlayers)
	slices.SortFunc(seated, func(a, b store.RoomPlayer) int { return a.Seat - b.Seat })
	idx := slices.IndexFunc(seated, func(rp store.RoomPlayer) bool { return rp.PlayerID == loserID })
	if idx < 0 {
		return 0, false
	}
	if policy == "loser_first" {
		return seated[idx].Seat, true
	}
	return seated[(idx+1)%len(seated)].Seat, true
}

// denseSeats returns a copy of players in seat order with each seat replaced
// by its position (0..n-1).
func denseSeats(players []store.RoomPlayer) []store.RoomPlayer {
	out := slices.Clone(players)
	slices.SortFunc(out, func(a, b store.RoomPlayer) int { return a.Seat - b.Seat })
	for i := range out {
		out[i].Seat = i
	}
	return out
}

// rotatePlayers returns a new slice with players rotated so that the player
// at firstSeat ends up at index 0. Relative order of remaining players is preserved.
func rotatePlayers(players []engine.Player, firstSeat int) []engine.Player {
	if firstSeat == 0 || len(players) == 0 {
		return players
	}
	n := len(players)
	rotated := make([]engine.Player, n)
	for i := range players {
		rotated[i] = players[(firstSeat+i)%n]
	}
	return rotated
}

// --- Room code generation ----------------------------------------------------

const roomCodeChars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
const roomCodeLen = 6

func generateRoomCode() (string, error) {
	b := make([]byte, roomCodeLen)
	for i := range b {
		n, err := randutil.Intn(len(roomCodeChars))
		if err != nil {
			return "", fmt.Errorf("generateRoomCode: %w", err)
		}
		b[i] = roomCodeChars[n]
	}
	return string(b), nil
}

// --- Misc helpers ------------------------------------------------------------

func clamp(val, min, max int) int {
	if val < min {
		return min
	}
	if val > max {
		return max
	}
	return val
}
