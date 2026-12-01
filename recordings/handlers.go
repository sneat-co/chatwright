package recordings

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/sneat-co/chatwright/quota"
)

// Handler exposes the recordings surface over a Service.
type Handler struct {
	svc      *Service
	identity UserIdentity
}

// NewHandler wraps a Service in an HTTP Handler.
func NewHandler(svc *Service, identity UserIdentity) *Handler {
	return &Handler{svc: svc, identity: identity}
}

// Register wires the recordings routes onto mux (Go 1.22 method+pattern
// mux):
//
//	POST /v0/api4chatwright/save-recording                   — save into the caller's personal space
//	GET  /v0/api4chatwright/list-recordings?spaceID=...       — metadata only, members of spaceID
//	GET  /v0/api4chatwright/get-recording?spaceID=...&id=...  — full bundle, members of spaceID
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v0/api4chatwright/save-recording", h.saveRecording)
	mux.HandleFunc("GET /v0/api4chatwright/list-recordings", h.listRecordings)
	mux.HandleFunc("GET /v0/api4chatwright/get-recording", h.getRecording)
}

func (h *Handler) saveRecording(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, MaxUploadBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "could not read request body")
		return
	}
	if len(body) > MaxUploadBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("recording exceeds the %d-byte upload limit", MaxUploadBytes))
		return
	}
	rec, err := h.svc.SaveRecording(r.Context(), userID, body)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	respBody := map[string]any{
		"spaceID":   rec.SpaceID,
		"recording": rec.Dbo.Summary(rec.ID),
	}
	// The quota block is informational (sell-at-the-limit counter, see
	// README.md's "Wire contract" section): its own failure must never mask
	// a save that already succeeded, so it's included best-effort.
	if quotaMeta, err := h.svc.RecordingsQuota(r.Context(), rec.SpaceID); err == nil {
		respBody["quota"] = quotaMeta
	}
	writeJSON(w, http.StatusCreated, respBody)
}

func (h *Handler) listRecordings(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	spaceID := r.URL.Query().Get("spaceID")
	if spaceID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "spaceID is required")
		return
	}
	summaries, err := h.svc.ListRecordings(r.Context(), spaceID, userID)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	respBody := map[string]any{"recordings": summaries}
	// The quota block lets a client render the sell-at-the-limit counter
	// without a save attempt (see README.md's "Wire contract" section);
	// its own failure must not fail an otherwise-successful list.
	if quotaMeta, err := h.svc.RecordingsQuota(r.Context(), spaceID); err == nil {
		respBody["quota"] = quotaMeta
	}
	writeJSON(w, http.StatusOK, respBody)
}

func (h *Handler) getRecording(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUser(w, r)
	if !ok {
		return
	}
	spaceID := r.URL.Query().Get("spaceID")
	id := r.URL.Query().Get("id")
	if spaceID == "" || id == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "spaceID and id are required")
		return
	}
	rec, err := h.svc.GetRecording(r.Context(), spaceID, id, userID)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        rec.ID,
		"spaceID":   rec.SpaceID,
		"title":     rec.Dbo.Title,
		"format":    rec.Dbo.Format,
		"platform":  rec.Dbo.Platform,
		"sizeBytes": rec.Dbo.SizeBytes,
		"createdAt": rec.Dbo.CreatedAt,
		"createdBy": rec.Dbo.CreatedBy,
		"bundle":    jsonv1.RawMessage(rec.Dbo.Bundle),
	})
}

func (h *Handler) requireUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := h.identity.UserID(r.Context(), bearerToken(r))
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "sign in to perform this action")
		return "", false
	}
	return userID, true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, err error) {
	var limitErr *quota.LimitError
	if errors.As(err, &limitErr) {
		quota.WriteLimitError(w, limitErr)
		return
	}
	switch {
	case errors.Is(err, ErrNotSpaceMember):
		writeError(w, http.StatusForbidden, "forbidden", "you are not a member of this space")
	case errors.Is(err, ErrRecordingNotFound):
		writeError(w, http.StatusNotFound, "not_found", "recording not found")
	case errors.Is(err, ErrRecordingTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("recording exceeds the %d-byte upload limit", MaxUploadBytes))
	case errors.Is(err, ErrRecordingExceedsStorage):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
	case errors.Is(err, ErrInvalidBundle):
		writeError(w, http.StatusBadRequest, "invalid_bundle", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal", "unexpected error")
	}
}

func bearerToken(r *http.Request) string {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(t)
	}
	return ""
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.MarshalEncode(jsontext.NewEncoder(w), body, jsonv1.DefaultOptionsV1())
}

func writeError(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]string{"error": errCode, "message": msg})
}
