package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
	"github.com/recess/shared/audit"
	sharedmw "github.com/recess/shared/middleware"
)

func handleCreateReport(st store.Store) http.HandlerFunc {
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

		var req struct {
			ReportedID string          `json:"reported_id"`
			Reason     string          `json:"reason"`
			Context    json.RawMessage `json:"context"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if req.Reason == "" {
			writeError(w, http.StatusBadRequest, "reason is required")
			return
		}
		if tooLong(req.Reason) {
			writeError(w, http.StatusBadRequest, "reason is too long")
			return
		}
		reportedID, err := uuid.Parse(req.ReportedID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid reported_id")
			return
		}
		if reportedID == playerID {
			writeError(w, http.StatusBadRequest, "cannot report yourself")
			return
		}

		ctx := json.RawMessage(`{}`)
		if req.Context != nil {
			ctx = req.Context
		}

		report, err := st.CreateReport(r.Context(), store.CreateReportParams{
			ReporterID: playerID,
			ReportedID: reportedID,
			Reason:     req.Reason,
			Context:    ctx,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create report")
			return
		}
		writeJSON(w, http.StatusCreated, report)
	}
}

func handleListPendingReports(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		offset := 0
		if v := r.URL.Query().Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
				limit = n
			}
		}
		if v := r.URL.Query().Get("offset"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				offset = n
			}
		}
		reports, err := st.ListPendingReports(r.Context(), limit, offset)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list reports")
			return
		}
		// Go serializes a nil slice as JSON `null`; the frontend expects an
		// array and calls `.filter()` on the result.
		if reports == nil {
			reports = []store.PlayerReport{}
		}
		writeJSON(w, http.StatusOK, reports)
	}
}

func handleListReportsByPlayer(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, err := uuid.Parse(chi.URLParam(r, "playerID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid player id")
			return
		}
		reports, err := st.ListReportsByPlayer(r.Context(), playerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list reports")
			return
		}
		if reports == nil {
			reports = []store.PlayerReport{}
		}
		writeJSON(w, http.StatusOK, reports)
	}
}

func handleReviewReport(st store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reportID, err := uuid.Parse(chi.URLParam(r, "reportID"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid report id")
			return
		}
		var req struct {
			Resolution *string `json:"resolution"`
			BanID      *string `json:"ban_id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		if req.Resolution != nil && tooLong(*req.Resolution) {
			writeError(w, http.StatusBadRequest, "resolution is too long")
			return
		}

		callerID, _ := sharedmw.PlayerIDFromContext(r.Context())

		var banID *uuid.UUID
		if req.BanID != nil {
			parsed, err := uuid.Parse(*req.BanID)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid ban_id")
				return
			}
			banID = &parsed
		}

		// The resolution is the reason of a review; it stays optional because
		// dismissing an unfounded report needs no explanation.
		entry := store.AuditEntry{
			ActorID:    callerID,
			Action:     audit.ActionReportReviewed,
			TargetType: "report",
			TargetID:   reportID.String(),
		}
		if req.Resolution != nil {
			entry.Reason = strings.TrimSpace(*req.Resolution)
		}
		if banID != nil {
			entry.Details = map[string]any{"ban_id": banID.String()}
		}
		if err := st.ReviewReport(r.Context(), store.ReviewReportParams{
			ReportID:   reportID,
			ReviewedBy: callerID,
			Resolution: req.Resolution,
			BanID:      banID,
		}, entry); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "report not found or already reviewed")
				return
			}
			if errors.Is(err, store.ErrBanNotOfReportedPlayer) {
				writeError(w, http.StatusBadRequest, "ban does not belong to the reported player")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to review report")
			return
		}
		sharedmw.MarkAuditRecorded(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}
}
