package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"codecamp-ide/api/internal/store"
)

func newTestHandler() (*Handler, store.Store) {
	s := store.NewMemoryStore()
	return NewHandler(s, time.Hour), s
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v (body: %s)", err, rec.Body.String())
	}
	return v
}

type checkResp struct {
	Exists      bool   `json:"exists"`
	HasPassword bool   `json:"hasPassword"`
	Username    string `json:"username"`
}

type sessionResp struct {
	User  publicUser `json:"user"`
	Token string     `json:"token"`
}

func TestCheckUnknownEmail(t *testing.T) {
	h, _ := newTestHandler()
	rec := doJSON(t, h.Routes(), "POST", "/check", map[string]string{"email": "new@kid.com"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	got := decode[checkResp](t, rec)
	if got.Exists || got.HasPassword {
		t.Fatalf("expected not-exists, got %+v", got)
	}
}

func TestRegisterThenCheckAndLogin(t *testing.T) {
	h, _ := newTestHandler()
	r := h.Routes()

	rec := doJSON(t, r, "POST", "/register", map[string]string{
		"email": "Kid@Example.com", "username": "space-cat", "password": "moon42",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("register status = %d body=%s", rec.Code, rec.Body.String())
	}
	sess := decode[sessionResp](t, rec)
	if sess.Token == "" || sess.User.Email != "kid@example.com" || sess.User.Role != store.RoleStudent {
		t.Fatalf("bad session: %+v", sess)
	}

	// check now reports exists + hasPassword
	rec = doJSON(t, r, "POST", "/check", map[string]string{"email": "kid@example.com"}, "")
	got := decode[checkResp](t, rec)
	if !got.Exists || !got.HasPassword || got.Username != "space-cat" {
		t.Fatalf("check after register: %+v", got)
	}

	// login works, case-insensitive email
	rec = doJSON(t, r, "POST", "/login", map[string]string{"email": "KID@example.com", "password": "moon42"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}

	// wrong password rejected
	rec = doJSON(t, r, "POST", "/login", map[string]string{"email": "kid@example.com", "password": "wrong"}, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", rec.Code)
	}
}

func TestRegisterDuplicateRejected(t *testing.T) {
	h, _ := newTestHandler()
	r := h.Routes()
	body := map[string]string{"email": "kid@example.com", "username": "a", "password": "moon42"}
	doJSON(t, r, "POST", "/register", body, "")
	rec := doJSON(t, r, "POST", "/register", body, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d", rec.Code)
	}
}

func TestRegisterShortPasswordRejected(t *testing.T) {
	h, _ := newTestHandler()
	rec := doJSON(t, h.Routes(), "POST", "/register", map[string]string{
		"email": "kid@example.com", "username": "a", "password": "abc",
	}, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short password status = %d", rec.Code)
	}
}

func TestSetPasswordForLegacyUser(t *testing.T) {
	h, s := newTestHandler()
	r := h.Routes()
	// Legacy email-only account (no password).
	if _, err := s.UpsertUser("legacy@example.com", "old-timer"); err != nil {
		t.Fatal(err)
	}

	// check reports exists without password
	rec := doJSON(t, r, "POST", "/check", map[string]string{"email": "legacy@example.com"}, "")
	got := decode[checkResp](t, rec)
	if !got.Exists || got.HasPassword || got.Username != "old-timer" {
		t.Fatalf("check legacy: %+v", got)
	}

	// login without password set → 409
	rec = doJSON(t, r, "POST", "/login", map[string]string{"email": "legacy@example.com", "password": "anything"}, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("login passwordless status = %d", rec.Code)
	}

	// set-password succeeds and returns a session
	rec = doJSON(t, r, "POST", "/set-password", map[string]string{"email": "legacy@example.com", "password": "moon42"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("set-password status = %d body=%s", rec.Code, rec.Body.String())
	}
	sess := decode[sessionResp](t, rec)
	if sess.Token == "" {
		t.Fatal("no token after set-password")
	}

	// second set-password rejected — password already exists
	rec = doJSON(t, r, "POST", "/set-password", map[string]string{"email": "legacy@example.com", "password": "hacked"}, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("re-set-password status = %d", rec.Code)
	}

	// and login now works
	rec = doJSON(t, r, "POST", "/login", map[string]string{"email": "legacy@example.com", "password": "moon42"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login after set-password status = %d", rec.Code)
	}
}

func TestSetUserPasswordResetsLogin(t *testing.T) {
	h, s := newTestHandler()
	// Seeded passwordless instructor, like ADMIN_EMAILS produces.
	if err := s.PromoteToInstructor("boss@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := SetUserPassword(s, "boss@example.com", "newpass"); err != nil {
		t.Fatalf("set password: %v", err)
	}

	// The new password now logs in.
	rec := doJSON(t, h.Routes(), "POST", "/login",
		map[string]string{"email": "boss@example.com", "password": "newpass"}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login after reset = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSetUserPasswordUnknownEmail(t *testing.T) {
	_, s := newTestHandler()
	if err := SetUserPassword(s, "nobody@example.com", "whatever"); err == nil {
		t.Fatal("expected error for unknown email")
	}
}

func TestSetUserPasswordTooShort(t *testing.T) {
	_, s := newTestHandler()
	_ = s.PromoteToInstructor("boss@example.com")
	if err := SetUserPassword(s, "boss@example.com", "no"); err == nil {
		t.Fatal("expected error for short password")
	}
}

func TestMeAndLogout(t *testing.T) {
	h, _ := newTestHandler()
	r := h.Routes()
	rec := doJSON(t, r, "POST", "/register", map[string]string{
		"email": "kid@example.com", "username": "a", "password": "moon42",
	}, "")
	sess := decode[sessionResp](t, rec)

	rec = doJSON(t, r, "GET", "/me", nil, sess.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("me status = %d", rec.Code)
	}
	me := decode[map[string]publicUser](t, rec)
	if me["user"].Email != "kid@example.com" {
		t.Fatalf("me user: %+v", me)
	}

	rec = doJSON(t, r, "POST", "/logout", nil, sess.Token)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", rec.Code)
	}

	rec = doJSON(t, r, "GET", "/me", nil, sess.Token)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout status = %d", rec.Code)
	}
}

func TestUserResponseNeverLeaksHash(t *testing.T) {
	h, _ := newTestHandler()
	rec := doJSON(t, h.Routes(), "POST", "/register", map[string]string{
		"email": "kid@example.com", "username": "a", "password": "moon42",
	}, "")
	if bytes.Contains(rec.Body.Bytes(), []byte("$2")) || bytes.Contains(rec.Body.Bytes(), []byte("passwordHash")) {
		t.Fatalf("response leaks password hash: %s", rec.Body.String())
	}
}

func TestRequireAuthMiddleware(t *testing.T) {
	h, s := newTestHandler()
	r := h.Routes()

	protected := RequireAuth(s)(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		u, ok := UserFrom(req.Context())
		if !ok {
			t.Fatal("no user in context")
		}
		w.Write([]byte(u.Email))
	}))

	// no token → 401
	rec := doJSON(t, protected, "GET", "/", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token status = %d", rec.Code)
	}

	// bogus token → 401
	rec = doJSON(t, protected, "GET", "/", nil, "deadbeef")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token status = %d", rec.Code)
	}

	// valid token → 200 with user in context
	reg := doJSON(t, r, "POST", "/register", map[string]string{
		"email": "kid@example.com", "username": "a", "password": "moon42",
	}, "")
	sess := decode[sessionResp](t, reg)
	rec = doJSON(t, protected, "GET", "/", nil, sess.Token)
	if rec.Code != http.StatusOK || rec.Body.String() != "kid@example.com" {
		t.Fatalf("valid token: %d %q", rec.Code, rec.Body.String())
	}
}

func TestSessionExpiry(t *testing.T) {
	s := store.NewMemoryStore()
	u, err := s.CreateUser("kid@example.com", "a", "hash", store.RoleStudent)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.CreateSession(u.ID, -time.Minute) // already expired
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSessionUser(token); err != store.ErrNotFound {
		t.Fatalf("expired session err = %v, want ErrNotFound", err)
	}
}

func TestRequireInstructor(t *testing.T) {
	h, s := newTestHandler()
	r := h.Routes()

	adminOnly := RequireAuth(s)(RequireInstructor(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// student → 403
	reg := doJSON(t, r, "POST", "/register", map[string]string{
		"email": "kid@example.com", "username": "a", "password": "moon42",
	}, "")
	sess := decode[sessionResp](t, reg)
	rec := doJSON(t, adminOnly, "GET", "/", nil, sess.Token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("student status = %d", rec.Code)
	}

	// promoted instructor → 200
	if err := s.PromoteToInstructor("teach@example.com"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, r, "POST", "/set-password", map[string]string{"email": "teach@example.com", "password": "moon42"}, "")
	tsess := decode[sessionResp](t, rec)
	if tsess.User.Role != store.RoleInstructor {
		t.Fatalf("promoted role = %q", tsess.User.Role)
	}
	rec = doJSON(t, adminOnly, "GET", "/", nil, tsess.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("instructor status = %d", rec.Code)
	}
}
