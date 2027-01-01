package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/recess/shared/avatar"
	"github.com/recess/shared/pgpool"
)

// --- Models ------------------------------------------------------------------

type FriendshipStatus string

const (
	FriendshipStatusPending  FriendshipStatus = "pending"
	FriendshipStatusAccepted FriendshipStatus = "accepted"
	FriendshipStatusBlocked  FriendshipStatus = "blocked"
)

type Friendship struct {
	RequesterID uuid.UUID        `json:"requester_id"`
	AddresseeID uuid.UUID        `json:"addressee_id"`
	Status      FriendshipStatus `json:"status"`
	Note        *string          `json:"note,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type FriendshipView struct {
	FriendID        uuid.UUID `json:"friend_id"`
	FriendUsername  string    `json:"friend_username"`
	FriendAvatarURL *string   `json:"friend_avatar_url,omitempty"`
	// FriendAvatar is the stored spec, or the default for the friend's id.
	FriendAvatar avatar.Spec      `json:"friend_avatar"`
	Status       FriendshipStatus `json:"status"`
	CreatedAt    time.Time        `json:"created_at"`
}

// BlockedPlayer is a player the owner of a block list has blocked. Avatar
// is the stored spec, or the default for the player's id.
type BlockedPlayer struct {
	PlayerID  uuid.UUID   `json:"player_id"`
	Username  string      `json:"username"`
	Avatar    avatar.Spec `json:"avatar"`
	BlockedAt time.Time   `json:"blocked_at"`
}

type PlayerMute struct {
	MuterID   uuid.UUID `json:"muter_id"`
	MutedID   uuid.UUID `json:"muted_id"`
	CreatedAt time.Time `json:"created_at"`
}

type Ban struct {
	ID        uuid.UUID  `json:"id"`
	PlayerID  uuid.UUID  `json:"player_id"`
	BannedBy  uuid.UUID  `json:"banned_by"`
	Reason    *string    `json:"reason,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	LiftedAt  *time.Time `json:"lifted_at,omitempty"`
	LiftedBy  *uuid.UUID `json:"lifted_by,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type ReportStatus string

const (
	ReportStatusPending  ReportStatus = "pending"
	ReportStatusReviewed ReportStatus = "reviewed"
)

type PlayerReport struct {
	ID         uuid.UUID    `json:"id"`
	ReporterID uuid.UUID    `json:"reporter_id"`
	ReportedID uuid.UUID    `json:"reported_id"`
	Reason     string       `json:"reason"`
	Context    []byte       `json:"context"`
	Status     ReportStatus `json:"status"`
	ReviewedBy *uuid.UUID   `json:"reviewed_by,omitempty"`
	ReviewedAt *time.Time   `json:"reviewed_at,omitempty"`
	Resolution *string      `json:"resolution,omitempty"`
	BanID      *uuid.UUID   `json:"ban_id,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
}

// FeedbackStatus is where an admin put a feedback entry in triage.
type FeedbackStatus string

const (
	FeedbackStatusNew    FeedbackStatus = "new"
	FeedbackStatusSeen   FeedbackStatus = "seen"
	FeedbackStatusClosed FeedbackStatus = "closed"
)

// Feedback is one in-app feedback entry without its screenshot bytes, which
// are served separately (GetFeedbackScreenshot).
type Feedback struct {
	ID            uuid.UUID      `json:"id"`
	PlayerID      uuid.UUID      `json:"player_id"`
	Category      string         `json:"category"`
	Description   string         `json:"description"`
	AppVersion    string         `json:"app_version"`
	Route         string         `json:"route"`
	HasScreenshot bool           `json:"has_screenshot"`
	Status        FeedbackStatus `json:"status"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// FeedbackScreenshot is a stored screenshot and its media type.
type FeedbackScreenshot struct {
	Data        []byte
	ContentType string
}

type PlayerProfile struct {
	PlayerID uuid.UUID `json:"player_id"`
	// Username + AvatarURL + IsBot + BotProfile are denormalised from players
	// so the profile page can render identity + badges without a second fetch.
	Username   string  `json:"username"`
	AvatarURL  *string `json:"avatar_url,omitempty"`
	IsBot      bool    `json:"is_bot"`
	BotProfile *string `json:"bot_profile,omitempty"`
	// Avatar is the stored spec, or avatar.Default(player id) when the player
	// never saved one, so every account has an avatar.
	Avatar       avatar.Spec `json:"avatar"`
	DisplayName  *string     `json:"display_name,omitempty"`
	Pronouns     *string     `json:"pronouns,omitempty"`
	Bio          *string     `json:"bio,omitempty"`
	Country      *string     `json:"country,omitempty"` // ISO 3166-1 alpha-2
	FavoriteGame *string     `json:"favorite_game,omitempty"`
	// Title is the key of an achievement the player has unlocked.
	Title       *string   `json:"title,omitempty"`
	BannerColor *string   `json:"banner_color,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type PlayerAchievement struct {
	ID             uuid.UUID `json:"id"`
	PlayerID       uuid.UUID `json:"player_id"`
	AchievementKey string    `json:"achievement_key"`
	Tier           int       `json:"tier"`
	Progress       int       `json:"progress"`
	UnlockedAt     time.Time `json:"unlocked_at"`
}

// AchievementUpdate is the new tier and progress computed for one achievement.
type AchievementUpdate struct {
	Key      string
	Tier     int
	Progress int
}

// OutboxTask is an Asynq task recorded in users.task_outbox. It is written in
// the same transaction as the change it announces and relayed afterwards.
type OutboxTask struct {
	EventID  uuid.UUID
	TaskType string
	Queue    string
	Payload  []byte
}

// SessionAchievementWrites is what applying one session to a player writes,
// all in one transaction.
type SessionAchievementWrites struct {
	Updates []AchievementUpdate
	Tasks   []OutboxTask
}

// --- Params ------------------------------------------------------------------

type IssueBanParams struct {
	PlayerID  uuid.UUID
	BannedBy  uuid.UUID
	Reason    *string
	ExpiresAt *time.Time
}

type CreateReportParams struct {
	ReporterID uuid.UUID
	ReportedID uuid.UUID
	Reason     string
	Context    []byte
}

type ReviewReportParams struct {
	ReportID   uuid.UUID
	ReviewedBy uuid.UUID
	Resolution *string
	BanID      *uuid.UUID
}

// CreateFeedbackParams is a validated feedback entry. Screenshot is nil when
// the player attached none; ScreenshotType is then empty.
type CreateFeedbackParams struct {
	PlayerID       uuid.UUID
	Category       string
	Description    string
	AppVersion     string
	Route          string
	Screenshot     []byte
	ScreenshotType string
}

// UpsertProfileParams replaces every editable profile field; nil clears one.
// The avatar is written separately by UpdateAvatar.
type UpsertProfileParams struct {
	PlayerID     uuid.UUID
	DisplayName  *string
	Pronouns     *string
	Bio          *string
	Country      *string
	FavoriteGame *string
	Title        *string
	BannerColor  *string
}

// --- Store interface ---------------------------------------------------------

type Store interface {
	// Friendships
	GetFriendship(ctx context.Context, playerA, playerB uuid.UUID) (Friendship, error)
	ListFriends(ctx context.Context, playerID uuid.UUID) ([]FriendshipView, error)
	ListPendingFriendRequests(ctx context.Context, playerID uuid.UUID) ([]FriendshipView, error)
	// SendFriendRequest returns a pending row, or the accepted row when the
	// addressee had already asked the requester. See the pgStore method for
	// the error cases.
	SendFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (Friendship, error)
	AcceptFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) (Friendship, error)
	DeclineFriendRequest(ctx context.Context, requesterID, addresseeID uuid.UUID) error
	BlockPlayer(ctx context.Context, requesterID, addresseeID uuid.UUID) (Friendship, error)
	UnblockPlayer(ctx context.Context, requesterID, addresseeID uuid.UUID) error
	// ListBlockedPlayers returns the players playerID has blocked, newest
	// first. Blocks other players placed on playerID are not included.
	ListBlockedPlayers(ctx context.Context, playerID uuid.UUID) ([]BlockedPlayer, error)
	RemoveFriend(ctx context.Context, playerA, playerB uuid.UUID) error

	// Mutes
	MutePlayer(ctx context.Context, muterID, mutedID uuid.UUID) error
	UnmutePlayer(ctx context.Context, muterID, mutedID uuid.UUID) error
	GetMutedPlayers(ctx context.Context, playerID uuid.UUID) ([]PlayerMute, error)

	// Bans. IssueBan and LiftBan return ErrForbidden unless the actor's
	// current role is strictly higher than the target's; owners can never be
	// banned and nobody can ban or unban themselves.
	//
	// Admin writes take the AuditEntry of the action and commit it in the
	// same transaction, so no admin change exists without its audit row.
	IssueBan(ctx context.Context, params IssueBanParams, audit AuditEntry) (Ban, error)
	GetBan(ctx context.Context, banID uuid.UUID) (Ban, error)
	LiftBan(ctx context.Context, banID, liftedBy uuid.UUID, audit AuditEntry) error
	CheckActiveBan(ctx context.Context, playerID uuid.UUID) (*Ban, error) // nil = not banned
	ListBans(ctx context.Context, playerID uuid.UUID) ([]Ban, error)

	// Reports
	CreateReport(ctx context.Context, params CreateReportParams) (PlayerReport, error)
	ReviewReport(ctx context.Context, params ReviewReportParams, audit AuditEntry) error
	ListPendingReports(ctx context.Context, limit, offset int) ([]PlayerReport, error)
	ListReportsByPlayer(ctx context.Context, reportedID uuid.UUID) ([]PlayerReport, error)

	// Feedback. Players only create entries (the sender is always the
	// caller); listing, screenshots and status changes are admin only.
	CreateFeedback(ctx context.Context, params CreateFeedbackParams) (Feedback, error)
	// ListFeedback returns entries newest first; an empty status lists all.
	ListFeedback(ctx context.Context, status FeedbackStatus, limit, offset int) ([]Feedback, error)
	// GetFeedbackScreenshot returns ErrNotFound when the entry does not
	// exist or has no screenshot.
	GetFeedbackScreenshot(ctx context.Context, feedbackID uuid.UUID) (FeedbackScreenshot, error)
	// SetFeedbackStatus returns ErrNotFound when the entry does not exist.
	SetFeedbackStatus(ctx context.Context, feedbackID uuid.UUID, status FeedbackStatus) error

	// Profiles
	GetProfile(ctx context.Context, playerID uuid.UUID) (PlayerProfile, error)
	// UpsertProfile returns ErrTitleNotUnlocked when Title names an
	// achievement the player has not unlocked. It never writes an avatar.
	UpsertProfile(ctx context.Context, params UpsertProfileParams) (PlayerProfile, error)
	// UpdateAvatar stores a spec the caller already validated. A spec equal
	// to the player's generated default is stored as NULL: only customised
	// avatars are stored, defaults are generated on read.
	UpdateAvatar(ctx context.Context, playerID uuid.UUID, spec avatar.Spec) (PlayerProfile, error)
	// GetAvatars returns the avatar of every given player: the stored spec,
	// or the default generated from the id (also for ids with no player).
	GetAvatars(ctx context.Context, playerIDs []uuid.UUID) (map[uuid.UUID]avatar.Spec, error)

	// Achievements
	// UpsertAchievement writes one row directly. Session-driven progress must
	// go through ApplySessionAchievements, which dedupes and serializes it.
	UpsertAchievement(ctx context.Context, playerID uuid.UUID, key string, tier, progress int) (PlayerAchievement, error)
	ListAchievements(ctx context.Context, playerID uuid.UUID) ([]PlayerAchievement, error)
	// ApplySessionAchievements applies one finished session to a player's
	// achievements exactly once. compute receives the player's current rows
	// and returns the writes to make, including outbox tasks that commit with
	// them. Returns applied=false, without calling compute, when the
	// (sessionID, playerID) pair was already applied. A compute error rolls
	// the transaction back.
	ApplySessionAchievements(ctx context.Context, sessionID, playerID uuid.UUID, compute func(current []PlayerAchievement) (SessionAchievementWrites, error)) (applied bool, err error)

	// Search
	FindPlayerByUsername(ctx context.Context, username string) (Player, error)

	// Admin — players
	ListPlayers(ctx context.Context, limit, offset int) ([]Player, error)
	// SetPlayerRole changes a player's role and, when it actually changes,
	// revokes every refresh token family of the player, returning their IDs.
	// The previous role is added to audit.Details as old_role.
	SetPlayerRole(ctx context.Context, playerID uuid.UUID, role PlayerRole, audit AuditEntry) (revokedSessions []uuid.UUID, err error)
	GetPlayerRole(ctx context.Context, playerID uuid.UUID) (PlayerRole, error) // ErrNotFound if missing

	// Admin — allowed emails
	ListAllowedEmails(ctx context.Context) ([]AllowedEmail, error)
	AddAllowedEmail(ctx context.Context, params AddAllowedEmailParams, audit AuditEntry) (AllowedEmail, error)
	// RemoveAllowedEmail also revokes the families of the players signed in
	// with that email and returns them for the caller to announce.
	RemoveAllowedEmail(ctx context.Context, email string, maxRole PlayerRole, audit AuditEntry) ([]RevokedSessions, error)

	// Admin — audit logs
	// LogAction records an admin action that writes no row of its own.
	LogAction(ctx context.Context, e AuditEntry) error
	ListAuditLogs(ctx context.Context, filter AuditFilter) ([]AuditLog, error)
	// GetPresenceVisibility returns show_online_status per player (default
	// true).
	GetPresenceVisibility(ctx context.Context, playerIDs []uuid.UUID) (map[uuid.UUID]bool, error)
	// ListActivityFriends returns the accepted friends of playerID whose
	// game activity playerID may see (show_online_status not false, no
	// block either way), and every player in a block with playerID either
	// way.
	ListActivityFriends(ctx context.Context, playerID uuid.UUID) (friends, blocked []uuid.UUID, err error)
	// RecordRemoteAudit writes an audit:record task from another service,
	// once per event_id (dm_read repeats widen the row's page range).
	RecordRemoteAudit(ctx context.Context, e RemoteAuditEntry) (bool, error)

	// Player settings
	GetPlayerSettings(ctx context.Context, playerID uuid.UUID) (PlayerSettings, error)
	UpsertPlayerSettings(ctx context.Context, playerID uuid.UUID, settings PlayerSettingMap) (PlayerSettings, error)
}

// --- Postgres implementation -------------------------------------------------

type pgStore struct {
	db *pgxpool.Pool
}

// New connects to Postgres and returns a Store; opts tune the pool
// (pgpool.WithDSNFile).
func New(ctx context.Context, connStr string, opts ...pgpool.Option) (*pgStore, error) {
	pool, err := pgpool.New(ctx, connStr, opts...)
	if err != nil {
		return nil, fmt.Errorf("pgpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &pgStore{db: pool}, nil
}

// Close releases the connection pool.
func (s *pgStore) Close() {
	s.db.Close()
}

// Ping checks that the database answers, for the readiness probe.
func (s *pgStore) Ping(ctx context.Context) error {
	return s.db.Ping(ctx)
}
