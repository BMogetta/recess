package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/achievements"
	"github.com/recess/shared/avatar"
	apierrors "github.com/recess/shared/errors"
	sharedmw "github.com/recess/shared/middleware"
)

// Intentionally public — players can view each other's profiles in a multiplayer game.
// The response carries public profile fields only, never player settings.
// The write endpoints (handleUpsertProfile, handleUpdateAvatar) check ownership.
func handleGetProfile(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		profile, err := st.GetProfile(r.Context(), playerID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, apierrors.NotFound)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "get profile", "player_id", playerID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to get profile")
			return
		}
		writeJSON(w, http.StatusOK, profile)
	}
}

func handleUpsertProfile(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		var req profileInput
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		req.normalize()
		if err := req.validate(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		profile, err := st.UpsertProfile(r.Context(), store.UpsertProfileParams{
			PlayerID:     playerID,
			DisplayName:  req.DisplayName,
			Pronouns:     req.Pronouns,
			Bio:          req.Bio,
			Country:      req.Country,
			FavoriteGame: req.FavoriteGame,
			Title:        req.Title,
			BannerColor:  req.BannerColor,
		})
		if errors.Is(err, store.ErrTitleNotUnlocked) {
			writeError(w, http.StatusUnprocessableEntity, "title achievement not unlocked")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "profile: upsert failed", "player_id", playerID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to update profile")
			return
		}
		writeJSON(w, http.StatusOK, profile)
	}
}

// handleUpdateAvatar stores the caller's avatar spec. The spec is checked
// against the schema enums before it is stored, so only known option values
// ever reach a client's SVG renderer.
func handleUpdateAvatar(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())
		if callerID != playerID {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}

		var spec avatar.Spec
		if err := decodeJSON(r, &spec); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := avatar.Validate(spec); err != nil {
			writeError(w, http.StatusBadRequest, "invalid avatar spec")
			return
		}

		profile, err := st.UpdateAvatar(r.Context(), playerID, spec)
		if err != nil {
			slog.ErrorContext(r.Context(), "profile: avatar update failed", "player_id", playerID, "error", err)
			writeError(w, http.StatusInternalServerError, "failed to update avatar")
			return
		}
		writeJSON(w, http.StatusOK, profile)
	}
}

// Intentionally public — achievements are visible on player profiles.
func handleListAchievements(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		rows, err := st.ListAchievements(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list achievements")
			return
		}
		// The response schema is an array: a nil slice would encode as null.
		if rows == nil {
			rows = []store.PlayerAchievement{}
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// Achievement definition DTOs.
//
// Shape is deliberately minimal and JSON-friendly: ComputeProgress closures
// are server-only and never serialized.
type achievementTierDTO struct {
	Threshold      int    `json:"threshold"`
	NameKey        string `json:"name_key"`
	DescriptionKey string `json:"description_key"`
}

type achievementDefinitionDTO struct {
	Key            string               `json:"key"`
	NameKey        string               `json:"name_key"`
	DescriptionKey string               `json:"description_key,omitempty"`
	GameID         string               `json:"game_id"`
	Type           string               `json:"type"`
	Tiers          []achievementTierDTO `json:"tiers"`
}

// handleListAchievementDefinitions serves the achievement catalog. It is public
// (no auth, no ownership check): the catalog holds only names and unlock
// conditions as i18n keys, identical for every client, and no player data.
// Per-player progress stays behind auth on /players/{playerID}/achievements.
func handleListAchievementDefinitions() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		all := achievements.All()
		out := make([]achievementDefinitionDTO, 0, len(all))
		for _, d := range all {
			tiers := make([]achievementTierDTO, len(d.Tiers))
			for i, t := range d.Tiers {
				tiers[i] = achievementTierDTO{
					Threshold:      t.Threshold,
					NameKey:        t.NameKey,
					DescriptionKey: t.DescriptionKey,
				}
			}
			out = append(out, achievementDefinitionDTO{
				Key:            d.Key,
				NameKey:        d.NameKey,
				DescriptionKey: d.DescriptionKey,
				GameID:         d.GameID,
				Type:           d.Type,
				Tiers:          tiers,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"definitions": out})
	}
}
