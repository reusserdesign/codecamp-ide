package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	"codecamp-ide/api/internal/store"
)

// minPasswordLen is deliberately short — campers are kids on a private app,
// not internet accounts.
const minPasswordLen = 4

type Handler struct {
	store store.Store
	ttl   time.Duration
}

func NewHandler(s store.Store, ttl time.Duration) *Handler {
	return &Handler{store: s, ttl: ttl}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Post("/check", h.check)
	r.Post("/register", h.register)
	r.Post("/login", h.login)
	r.Post("/set-password", h.setPassword)
	r.Post("/logout", h.logout)
	r.Get("/me", h.me)
	return r
}

// publicUser is the user shape returned to clients — never the hash.
type publicUser struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

func toPublic(u store.User) publicUser {
	return publicUser{ID: u.ID, Email: u.Email, Username: u.Username, Role: u.Role, CreatedAt: u.CreatedAt}
}

type emailReq struct {
	Email string `json:"email"`
}

func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	var req emailReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	u, err := h.store.GetUserByEmail(req.Email)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"exists": false, "hasPassword": false, "username": ""})
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exists":      true,
		"hasPassword": u.PasswordHash != "",
		"username":    u.Username,
	})
}

type credentialsReq struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// signupPaused reports whether new-account creation is disabled by the
// instructor toggle. A missing/unreadable setting means "not paused".
func (h *Handler) signupPaused() bool {
	v, _ := h.store.GetSetting(store.SettingSignupPaused)
	return v == "true"
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	// When signups are paused, a stranger creating an account just sees a 404 —
	// the app looks like it isn't there. Existing accounts log in as normal.
	if h.signupPaused() {
		http.NotFound(w, r)
		return
	}
	var req credentialsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(req.Password) < minPasswordLen {
		writeErr(w, http.StatusBadRequest, errors.New("password too short"))
		return
	}
	if strings.TrimSpace(req.Username) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("username required"))
		return
	}
	if _, err := h.store.GetUserByEmail(req.Email); err == nil {
		writeErr(w, http.StatusConflict, errors.New("email already registered"))
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	u, err := h.store.CreateUser(req.Email, req.Username, string(hash), store.RoleStudent)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	h.respondWithSession(w, u)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req credentialsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	u, err := h.store.GetUserByEmail(req.Email)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusUnauthorized, errors.New("invalid email or password"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if u.PasswordHash == "" {
		// Legacy account that never set a password — the client should route
		// to the set-password step.
		writeJSON(w, http.StatusConflict, map[string]any{"error": "password not set", "needsPassword": true})
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		writeErr(w, http.StatusUnauthorized, errors.New("invalid email or password"))
		return
	}
	h.respondWithSession(w, u)
}

func (h *Handler) setPassword(w http.ResponseWriter, r *http.Request) {
	var req credentialsReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(req.Password) < minPasswordLen {
		writeErr(w, http.StatusBadRequest, errors.New("password too short"))
		return
	}
	u, err := h.store.GetUserByEmail(req.Email)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("no account for that email"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if u.PasswordHash != "" {
		// Only first-time setup goes through here — changing a password would
		// need the old one, which this endpoint doesn't take.
		writeErr(w, http.StatusConflict, errors.New("password already set"))
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := h.store.SetPasswordHash(u.ID, string(hash)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	u.PasswordHash = string(hash)
	h.respondWithSession(w, u)
}

// SetUserPassword bcrypts password and stores it for the account with the given
// email. Used by the `set-password` CLI for out-of-band resets — there's no
// HTTP path for changing an existing password.
func SetUserPassword(s store.Store, email, password string) error {
	if len(password) < minPasswordLen {
		return errors.New("password too short")
	}
	u, err := s.GetUserByEmail(email)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.SetPasswordHash(u.ID, string(hash))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token != "" {
		_ = h.store.DeleteSession(token)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	u, err := h.store.GetSessionUser(token)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, errors.New("not signed in"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toPublic(u)})
}

func (h *Handler) respondWithSession(w http.ResponseWriter, u store.User) {
	token, err := h.store.CreateSession(u.ID, h.ttl)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toPublic(u), "token": token})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
