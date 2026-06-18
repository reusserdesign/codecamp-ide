package users

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	"codecamp-ide/api/internal/auth"
	"codecamp-ide/api/internal/store"
)

type Handler struct {
	store store.Store
}

func NewHandler(s store.Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Post("/", h.upsert)
	r.Get("/{id}/pens/{lesson}", h.getLessonPen)
	r.Put("/{id}/pens/{lesson}", h.putLessonPen)
	return r
}

type upsertReq struct {
	Email    string `json:"email"`
	Username string `json:"username"`
}

func (h *Handler) upsert(w http.ResponseWriter, r *http.Request) {
	var req upsertReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	u, err := h.store.UpsertUser(req.Email, req.Username)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

var slugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// requireSelf ensures the {id} in the URL is the session user — user ids are
// short hex, so without this any signed-in kid could read another kid's work.
func requireSelf(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := chi.URLParam(r, "id")
	u, ok := auth.UserFrom(r.Context())
	if !ok || u.ID != userID {
		writeErr(w, http.StatusForbidden, errors.New("not your account"))
		return "", false
	}
	return userID, true
}

func (h *Handler) getLessonPen(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireSelf(w, r)
	if !ok {
		return
	}
	lesson := chi.URLParam(r, "lesson")
	if !slugRe.MatchString(lesson) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid lesson"))
		return
	}
	p, err := h.store.GetUserLessonPen(userID, lesson)
	if errors.Is(err, store.ErrNotFound) {
		// No saved pen for this (user, lesson) is the normal first-open state,
		// not an error — the client loads the lesson starter. Use 204 instead of
		// 404 so it doesn't spam the browser console with red errors.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) putLessonPen(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireSelf(w, r)
	if !ok {
		return
	}
	lesson := chi.URLParam(r, "lesson")
	if !slugRe.MatchString(lesson) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid lesson"))
		return
	}
	var p store.Pen
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := h.store.UpsertUserLessonPen(userID, lesson, p)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
