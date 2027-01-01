package api

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/avatar"
)

// mockStore is an in-memory implementation of store.Store for testing.
type mockStore struct {
	mu            sync.Mutex
	friendships   map[string]store.Friendship // key: "requesterID|addresseeID"
	mutes         map[string]store.PlayerMute // key: "muterID|mutedID"
	bans          map[uuid.UUID]store.Ban
	reports       map[uuid.UUID]store.PlayerReport
	feedback      []mockFeedback
	profiles      map[uuid.UUID]store.PlayerProfile
	achievements  map[uuid.UUID][]store.PlayerAchievement
	players       []store.Player
	allowedEmails map[string]store.AllowedEmail
	settings      map[uuid.UUID]store.PlayerSettings
	auditLogs     []store.AuditLog
	// inviteSessions is what RemoveAllowedEmail reports as revoked, by email.
	inviteSessions map[string][]store.RevokedSessions
	// sessions holds each player's active refresh token families, revoked
	// by SetPlayerRole like the real store does.
	sessions map[uuid.UUID][]uuid.UUID
	// roleErr and issueBanErr make GetPlayerRole and IssueBan fail.
	roleErr     error
	issueBanErr error
	// profileErr makes GetProfile fail.
	profileErr error
	// reportErr makes CreateReport fail.
	reportErr error
}

func newMockStore() *mockStore {
	return &mockStore{
		friendships:   make(map[string]store.Friendship),
		mutes:         make(map[string]store.PlayerMute),
		bans:          make(map[uuid.UUID]store.Ban),
		reports:       make(map[uuid.UUID]store.PlayerReport),
		profiles:      make(map[uuid.UUID]store.PlayerProfile),
		achievements:  make(map[uuid.UUID][]store.PlayerAchievement),
		players:       []store.Player{},
		allowedEmails: make(map[string]store.AllowedEmail),
		settings:      make(map[uuid.UUID]store.PlayerSettings),
		sessions:      make(map[uuid.UUID][]uuid.UUID),
	}
}

func friendKey(a, b uuid.UUID) string { return a.String() + "|" + b.String() }
func muteKey(a, b uuid.UUID) string   { return a.String() + "|" + b.String() }

// --- Friendships -------------------------------------------------------------

func (m *mockStore) GetFriendship(_ context.Context, playerA, playerB uuid.UUID) (store.Friendship, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.friendships[friendKey(playerA, playerB)]; ok {
		return f, nil
	}
	if f, ok := m.friendships[friendKey(playerB, playerA)]; ok {
		return f, nil
	}
	// Matches the Postgres store: no relationship is a zero value, not an error.
	return store.Friendship{}, nil
}

func (m *mockStore) ListFriends(_ context.Context, playerID uuid.UUID) ([]store.FriendshipView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.FriendshipView
	for _, f := range m.friendships {
		if f.Status == store.FriendshipStatusAccepted && (f.RequesterID == playerID || f.AddresseeID == playerID) {
			friendID := f.AddresseeID
			if f.AddresseeID == playerID {
				friendID = f.RequesterID
			}
			out = append(out, store.FriendshipView{
				FriendID:       friendID,
				FriendUsername: "mock-user",
				Status:         f.Status,
				CreatedAt:      f.CreatedAt,
			})
		}
	}
	if out == nil {
		out = []store.FriendshipView{}
	}
	return out, nil
}

func (m *mockStore) ListPendingFriendRequests(_ context.Context, playerID uuid.UUID) ([]store.FriendshipView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.FriendshipView
	for _, f := range m.friendships {
		if f.Status == store.FriendshipStatusPending && f.AddresseeID == playerID {
			out = append(out, store.FriendshipView{
				FriendID:       f.RequesterID,
				FriendUsername: "mock-user",
				Status:         f.Status,
				CreatedAt:      f.CreatedAt,
			})
		}
	}
	if out == nil {
		out = []store.FriendshipView{}
	}
	return out, nil
}

func (m *mockStore) SendFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) (store.Friendship, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := friendKey(requesterID, addresseeID)
	revKey := friendKey(addresseeID, requesterID)
	for _, k := range []string{key, revKey} {
		f, ok := m.friendships[k]
		if !ok {
			continue
		}
		switch {
		case f.Status == store.FriendshipStatusBlocked:
			return store.Friendship{}, store.ErrFriendshipBlocked
		case f.Status == store.FriendshipStatusAccepted:
			return store.Friendship{}, store.ErrAlreadyFriends
		case k == key:
			return store.Friendship{}, store.ErrFriendRequestPending
		}
	}
	if rev, ok := m.friendships[revKey]; ok {
		rev.Status = store.FriendshipStatusAccepted
		rev.UpdatedAt = time.Now()
		m.friendships[revKey] = rev
		return rev, nil
	}
	f := store.Friendship{
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      store.FriendshipStatusPending,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	m.friendships[key] = f
	return f, nil
}

func (m *mockStore) AcceptFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) (store.Friendship, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := friendKey(requesterID, addresseeID)
	f, ok := m.friendships[key]
	if !ok || f.Status != store.FriendshipStatusPending {
		return store.Friendship{}, store.ErrNotFound
	}
	f.Status = store.FriendshipStatusAccepted
	f.UpdatedAt = time.Now()
	m.friendships[key] = f
	return f, nil
}

func (m *mockStore) DeclineFriendRequest(_ context.Context, requesterID, addresseeID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := friendKey(requesterID, addresseeID)
	f, ok := m.friendships[key]
	if !ok || f.Status != store.FriendshipStatusPending {
		return store.ErrNotFound
	}
	delete(m.friendships, key)
	return nil
}

func (m *mockStore) BlockPlayer(_ context.Context, requesterID, addresseeID uuid.UUID) (store.Friendship, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Like the store: the reverse row goes unless it is the other player's block.
	reverse := friendKey(addresseeID, requesterID)
	if f, ok := m.friendships[reverse]; ok && f.Status != store.FriendshipStatusBlocked {
		delete(m.friendships, reverse)
	}

	key := friendKey(requesterID, addresseeID)
	f := store.Friendship{
		RequesterID: requesterID,
		AddresseeID: addresseeID,
		Status:      store.FriendshipStatusBlocked,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	m.friendships[key] = f
	return f, nil
}

func (m *mockStore) UnblockPlayer(_ context.Context, requesterID, addresseeID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := friendKey(requesterID, addresseeID)
	f, ok := m.friendships[key]
	if !ok || f.Status != store.FriendshipStatusBlocked {
		return store.ErrNotFound
	}
	delete(m.friendships, key)
	return nil
}

func (m *mockStore) ListBlockedPlayers(_ context.Context, playerID uuid.UUID) ([]store.BlockedPlayer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []store.BlockedPlayer{}
	for _, f := range m.friendships {
		if f.Status == store.FriendshipStatusBlocked && f.RequesterID == playerID {
			out = append(out, store.BlockedPlayer{
				PlayerID:  f.AddresseeID,
				Username:  "mock-user",
				Avatar:    avatar.Default(f.AddresseeID.String()),
				BlockedAt: f.UpdatedAt,
			})
		}
	}
	return out, nil
}

func (m *mockStore) RemoveFriend(_ context.Context, playerA, playerB uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	keyAB := friendKey(playerA, playerB)
	keyBA := friendKey(playerB, playerA)
	if f, ok := m.friendships[keyAB]; ok && f.Status == store.FriendshipStatusAccepted {
		delete(m.friendships, keyAB)
		return nil
	}
	if f, ok := m.friendships[keyBA]; ok && f.Status == store.FriendshipStatusAccepted {
		delete(m.friendships, keyBA)
		return nil
	}
	return store.ErrNotFound
}

// --- Mutes -------------------------------------------------------------------

func (m *mockStore) MutePlayer(_ context.Context, muterID, mutedID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mutes[muteKey(muterID, mutedID)] = store.PlayerMute{
		MuterID:   muterID,
		MutedID:   mutedID,
		CreatedAt: time.Now(),
	}
	return nil
}

func (m *mockStore) UnmutePlayer(_ context.Context, muterID, mutedID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := muteKey(muterID, mutedID)
	if _, ok := m.mutes[key]; !ok {
		return store.ErrNotFound
	}
	delete(m.mutes, key)
	return nil
}

func (m *mockStore) GetMutedPlayers(_ context.Context, playerID uuid.UUID) ([]store.PlayerMute, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.PlayerMute
	for _, mt := range m.mutes {
		if mt.MuterID == playerID {
			out = append(out, mt)
		}
	}
	if out == nil {
		out = []store.PlayerMute{}
	}
	return out, nil
}

// --- Bans --------------------------------------------------------------------

func (m *mockStore) IssueBan(_ context.Context, params store.IssueBanParams, entry store.AuditEntry) (store.Ban, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.issueBanErr != nil {
		return store.Ban{}, m.issueBanErr
	}
	ban := store.Ban{
		ID:        uuid.New(),
		PlayerID:  params.PlayerID,
		BannedBy:  params.BannedBy,
		Reason:    params.Reason,
		ExpiresAt: params.ExpiresAt,
		CreatedAt: time.Now(),
	}
	m.bans[ban.ID] = ban
	if entry.Details == nil {
		entry.Details = map[string]any{}
	}
	entry.Details["ban_id"] = ban.ID.String()
	m.recordAudit(entry)
	return ban, nil
}

func (m *mockStore) GetBan(_ context.Context, banID uuid.UUID) (store.Ban, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ban, ok := m.bans[banID]
	if !ok {
		return store.Ban{}, store.ErrNotFound
	}
	return ban, nil
}

func (m *mockStore) LiftBan(_ context.Context, banID, liftedBy uuid.UUID, entry store.AuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ban, ok := m.bans[banID]
	if !ok || ban.LiftedAt != nil {
		return store.ErrNotFound
	}
	now := time.Now()
	ban.LiftedAt = &now
	ban.LiftedBy = &liftedBy
	m.bans[banID] = ban
	m.recordAudit(entry)
	return nil
}

func (m *mockStore) CheckActiveBan(_ context.Context, playerID uuid.UUID) (*store.Ban, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bans {
		if b.PlayerID == playerID && b.LiftedAt == nil {
			return &b, nil
		}
	}
	return nil, nil
}

func (m *mockStore) ListBans(_ context.Context, playerID uuid.UUID) ([]store.Ban, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.Ban
	for _, b := range m.bans {
		if b.PlayerID == playerID {
			out = append(out, b)
		}
	}
	return out, nil // nil when empty, like a pgx scan loop
}

// --- Reports -----------------------------------------------------------------

func (m *mockStore) CreateReport(_ context.Context, params store.CreateReportParams) (store.PlayerReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.reportErr != nil {
		return store.PlayerReport{}, m.reportErr
	}
	rpt := store.PlayerReport{
		ID:         uuid.New(),
		ReporterID: params.ReporterID,
		ReportedID: params.ReportedID,
		Reason:     params.Reason,
		Context:    params.Context,
		Status:     store.ReportStatusPending,
		CreatedAt:  time.Now(),
	}
	m.reports[rpt.ID] = rpt
	return rpt, nil
}

func (m *mockStore) ReviewReport(_ context.Context, params store.ReviewReportParams, entry store.AuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rpt, ok := m.reports[params.ReportID]
	if !ok || rpt.Status != store.ReportStatusPending {
		return store.ErrNotFound
	}
	if params.BanID != nil {
		if ban, ok := m.bans[*params.BanID]; !ok || ban.PlayerID != rpt.ReportedID {
			return store.ErrBanNotOfReportedPlayer
		}
	}
	now := time.Now()
	rpt.Status = store.ReportStatusReviewed
	rpt.ReviewedBy = &params.ReviewedBy
	rpt.ReviewedAt = &now
	rpt.Resolution = params.Resolution
	rpt.BanID = params.BanID
	m.recordAudit(entry)
	m.reports[params.ReportID] = rpt
	return nil
}

func (m *mockStore) ListPendingReports(_ context.Context, _, _ int) ([]store.PlayerReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.PlayerReport
	for _, rpt := range m.reports {
		if rpt.Status == store.ReportStatusPending {
			out = append(out, rpt)
		}
	}
	if out == nil {
		out = []store.PlayerReport{}
	}
	return out, nil
}

func (m *mockStore) ListReportsByPlayer(_ context.Context, reportedID uuid.UUID) ([]store.PlayerReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.PlayerReport
	for _, rpt := range m.reports {
		if rpt.ReportedID == reportedID {
			out = append(out, rpt)
		}
	}
	if out == nil {
		out = []store.PlayerReport{}
	}
	return out, nil
}

// --- Profiles ----------------------------------------------------------------

func (m *mockStore) GetProfile(_ context.Context, playerID uuid.UUID) (store.PlayerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profileErr != nil {
		return store.PlayerProfile{}, m.profileErr
	}
	p, ok := m.profiles[playerID]
	if !ok {
		return store.PlayerProfile{}, store.ErrNotFound
	}
	return p, nil
}

func (m *mockStore) UpsertProfile(_ context.Context, params store.UpsertProfileParams) (store.PlayerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Same title rule as the SQL: the achievement must be unlocked (tier >= 1).
	if params.Title != nil {
		unlocked := false
		for _, a := range m.achievements[params.PlayerID] {
			if a.AchievementKey == *params.Title && a.Tier >= 1 {
				unlocked = true
			}
		}
		if !unlocked {
			return store.PlayerProfile{}, store.ErrTitleNotUnlocked
		}
	}
	spec := avatar.Default(params.PlayerID.String())
	if existing, ok := m.profiles[params.PlayerID]; ok {
		spec = existing.Avatar
	}
	p := store.PlayerProfile{
		PlayerID:     params.PlayerID,
		Avatar:       spec,
		DisplayName:  params.DisplayName,
		Pronouns:     params.Pronouns,
		Bio:          params.Bio,
		Country:      params.Country,
		FavoriteGame: params.FavoriteGame,
		Title:        params.Title,
		BannerColor:  params.BannerColor,
		UpdatedAt:    time.Now(),
	}
	m.profiles[params.PlayerID] = p
	return p, nil
}

func (m *mockStore) UpdateAvatar(_ context.Context, playerID uuid.UUID, spec avatar.Spec) (store.PlayerProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[playerID]
	if !ok {
		p = store.PlayerProfile{PlayerID: playerID}
	}
	p.Avatar = spec
	p.UpdatedAt = time.Now()
	m.profiles[playerID] = p
	return p, nil
}

func (m *mockStore) GetAvatars(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]avatar.Spec, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[uuid.UUID]avatar.Spec, len(ids))
	for _, id := range ids {
		if p, ok := m.profiles[id]; ok && p.Avatar.Version != 0 {
			out[id] = p.Avatar
			continue
		}
		out[id] = avatar.Default(id.String())
	}
	return out, nil
}

// --- Achievements ------------------------------------------------------------

func (m *mockStore) UpsertAchievement(_ context.Context, playerID uuid.UUID, key string, tier, progress int) (store.PlayerAchievement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Check if it already exists — update in place.
	for i, existing := range m.achievements[playerID] {
		if existing.AchievementKey == key {
			if tier > existing.Tier {
				m.achievements[playerID][i].Tier = tier
			}
			m.achievements[playerID][i].Progress = progress
			return m.achievements[playerID][i], nil
		}
	}
	a := store.PlayerAchievement{
		ID:             uuid.New(),
		PlayerID:       playerID,
		AchievementKey: key,
		Tier:           tier,
		Progress:       progress,
		UnlockedAt:     time.Now(),
	}
	m.achievements[playerID] = append(m.achievements[playerID], a)
	return a, nil
}

func (m *mockStore) ListAchievements(_ context.Context, playerID uuid.UUID) ([]store.PlayerAchievement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Like the Postgres store, a player with no rows gets a nil slice, so
	// handler tests see the same empty value production serializes.
	return m.achievements[playerID], nil
}

func (m *mockStore) ApplySessionAchievements(ctx context.Context, _, playerID uuid.UUID, compute func([]store.PlayerAchievement) (store.SessionAchievementWrites, error)) (bool, error) {
	current, _ := m.ListAchievements(ctx, playerID)
	writes, err := compute(current)
	if err != nil {
		return false, err
	}
	for _, u := range writes.Updates {
		if _, err := m.UpsertAchievement(ctx, playerID, u.Key, u.Tier, u.Progress); err != nil {
			return false, err
		}
	}
	return true, nil
}

// --- Admin: players ----------------------------------------------------------

func (m *mockStore) ListPlayers(_ context.Context, limit, offset int) ([]store.Player, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.players, nil
}

func (m *mockStore) GetPlayerRole(_ context.Context, playerID uuid.UUID) (store.PlayerRole, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.roleErr != nil {
		return "", m.roleErr
	}
	for _, p := range m.players {
		if p.ID == playerID && p.DeletedAt == nil {
			return p.Role, nil
		}
	}
	return "", store.ErrNotFound
}

// addPlayer seeds a player with the given role and returns its ID.
func (m *mockStore) addPlayer(role store.PlayerRole) uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := uuid.New()
	m.players = append(m.players, store.Player{ID: id, Username: "p-" + id.String()[:8], Role: role})
	return id
}

// markDeleted soft-deletes a seeded player.
func (m *mockStore) markDeleted(id uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for i := range m.players {
		if m.players[i].ID == id {
			m.players[i].DeletedAt = &now
		}
	}
}

// markBot flags a seeded player as a bot account.
func (m *mockStore) markBot(id uuid.UUID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.players {
		if m.players[i].ID == id {
			m.players[i].IsBot = true
		}
	}
}

func (m *mockStore) SetPlayerRole(_ context.Context, playerID uuid.UUID, role store.PlayerRole, entry store.AuditEntry) ([]uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, p := range m.players {
		if p.ID == playerID {
			if (p.Role == store.RoleOwner && role != store.RoleOwner) || (p.IsBot && role != store.RolePlayer) {
				return nil, store.ErrForbidden
			}
			m.players[i].Role = role
			if entry.Details == nil {
				entry.Details = map[string]any{}
			}
			entry.Details["old_role"] = string(p.Role)
			m.recordAudit(entry)
			if p.Role == role {
				return nil, nil
			}
			revoked := m.sessions[playerID]
			delete(m.sessions, playerID)
			return revoked, nil
		}
	}
	return nil, store.ErrNotFound
}

// --- Admin: allowed emails ---------------------------------------------------

func (m *mockStore) ListAllowedEmails(_ context.Context) ([]store.AllowedEmail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.AllowedEmail
	for _, e := range m.allowedEmails {
		out = append(out, e)
	}
	if out == nil {
		out = []store.AllowedEmail{}
	}
	return out, nil
}

func (m *mockStore) AddAllowedEmail(_ context.Context, params store.AddAllowedEmailParams, entry store.AuditEntry) (store.AllowedEmail, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.allowedEmails[params.Email]; ok && params.MaxRole != "" && roleRank(prev.Role) > roleRank(params.MaxRole) {
		return store.AllowedEmail{}, store.ErrForbidden
	}
	e := store.AllowedEmail{
		Email:     params.Email,
		Role:      params.Role,
		InvitedBy: params.InvitedBy,
		CreatedAt: time.Now(),
	}
	m.allowedEmails[params.Email] = e
	m.recordAudit(entry)
	return e, nil
}

func (m *mockStore) RemoveAllowedEmail(_ context.Context, email string, maxRole store.PlayerRole, entry store.AuditEntry) ([]store.RevokedSessions, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.allowedEmails[email]
	if !ok {
		return nil, store.ErrNotFound
	}
	if roleRank(e.Role) > roleRank(maxRole) {
		return nil, store.ErrForbidden
	}
	delete(m.allowedEmails, email)
	m.recordAudit(entry)
	return m.inviteSessions[email], nil
}

// roleRank mirrors the order of the player_role enum.
func roleRank(r store.PlayerRole) int {
	switch r {
	case store.RolePlayer:
		return 1
	case store.RoleManager:
		return 2
	case store.RoleOwner:
		return 3
	}
	return 0
}

// --- Player settings ---------------------------------------------------------

func (m *mockStore) GetPlayerSettings(_ context.Context, playerID uuid.UUID) (store.PlayerSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.settings[playerID]
	if !ok {
		// Return empty settings (handler returns defaults on the DB side).
		return store.PlayerSettings{
			PlayerID: playerID,
			Settings: store.PlayerSettingMap{},
		}, nil
	}
	return s, nil
}

func (m *mockStore) FindPlayerByUsername(_ context.Context, username string) (store.Player, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.players {
		if p.Username == username {
			return p, nil
		}
	}
	return store.Player{}, fmt.Errorf("player not found")
}

func (m *mockStore) UpsertPlayerSettings(_ context.Context, playerID uuid.UUID, settings store.PlayerSettingMap) (store.PlayerSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := store.PlayerSettings{
		PlayerID:  playerID,
		Settings:  settings,
		UpdatedAt: time.Now(),
	}
	m.settings[playerID] = s
	return s, nil
}

// --- Audit logs --------------------------------------------------------------

func (m *mockStore) LogAction(_ context.Context, e store.AuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recordAudit(e)
	return nil
}

// recordAudit appends e like the real store's insertAudit. Callers hold m.mu.
func (m *mockStore) recordAudit(e store.AuditEntry) {
	var detailsJSON []byte
	if e.Details != nil {
		detailsJSON, _ = json.Marshal(e.Details)
	}
	var reason *string
	if e.Reason != "" {
		r := e.Reason
		reason = &r
	}
	m.auditLogs = append(m.auditLogs, store.AuditLog{
		ID:         uuid.New(),
		ActorID:    e.ActorID,
		Action:     e.Action,
		TargetType: e.TargetType,
		TargetID:   e.TargetID,
		Reason:     reason,
		Details:    detailsJSON,
		Service:    store.ServiceUserService,
		CreatedAt:  time.Now(),
	})
}

func (m *mockStore) GetPresenceVisibility(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (m *mockStore) ListActivityFriends(_ context.Context, _ uuid.UUID) ([]uuid.UUID, []uuid.UUID, error) {
	return nil, nil, nil
}

func (m *mockStore) RecordRemoteAudit(_ context.Context, e store.RemoteAuditEntry) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	details, _ := json.Marshal(e.Details)
	m.auditLogs = append(m.auditLogs, store.AuditLog{
		ID: uuid.New(), ActorID: e.ActorID, Action: e.Action, TargetType: e.TargetType,
		TargetID: e.TargetID, Details: details, Service: e.Service, CreatedAt: e.OccurredAt,
	})
	return true, nil
}

func (m *mockStore) ListAuditLogs(_ context.Context, filter store.AuditFilter) ([]store.AuditLog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.AuditLog
	for _, l := range m.auditLogs {
		if filter.ActorID != nil && l.ActorID != *filter.ActorID {
			continue
		}
		if filter.TargetID != nil && l.TargetID != *filter.TargetID {
			continue
		}
		if filter.Service != nil && l.Service != *filter.Service {
			continue
		}
		if filter.Action != nil && l.Action != *filter.Action {
			continue
		}
		if filter.TargetType != nil && l.TargetType != *filter.TargetType {
			continue
		}
		if filter.From != nil && l.CreatedAt.Before(*filter.From) {
			continue
		}
		if filter.To != nil && l.CreatedAt.After(*filter.To) {
			continue
		}
		out = append(out, l)
	}
	if out == nil {
		out = []store.AuditLog{}
	}
	// Apply limit/offset
	if filter.Offset > 0 && filter.Offset < len(out) {
		out = out[filter.Offset:]
	} else if filter.Offset >= len(out) {
		return []store.AuditLog{}, nil
	}
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}
