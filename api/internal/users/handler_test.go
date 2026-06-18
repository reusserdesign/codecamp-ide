package users

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"codecamp-ide/api/internal/auth"
	"codecamp-ide/api/internal/store"
)

// authedGet runs a GET through the router with userID injected into context, as
// the real auth middleware would (requireSelf reads auth.UserFrom).
func authedGet(h *Handler, userID, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(auth.WithUser(req.Context(), store.User{ID: userID}))
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	return rec
}

func TestGetLessonPen_NoPenReturns204(t *testing.T) {
	h := NewHandler(store.NewMemoryStore())

	rec := authedGet(h, "u1", "/u1/pens/cosmic-crunchies-3")
	// No saved pen yet must be 204 (not 404) so the browser console stays clean;
	// the client treats it as "load the lesson starter".
	if rec.Code != http.StatusNoContent {
		t.Fatalf("no-pen GET: got %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("204 should have empty body, got %q", rec.Body.String())
	}
}

func TestGetLessonPen_ExistingPenReturns200(t *testing.T) {
	s := store.NewMemoryStore()
	if _, err := s.UpsertUserLessonPen("u1", "cosmic-crunchies-3", store.Pen{Title: "mine"}); err != nil {
		t.Fatalf("seed pen: %v", err)
	}
	h := NewHandler(s)

	rec := authedGet(h, "u1", "/u1/pens/cosmic-crunchies-3")
	if rec.Code != http.StatusOK {
		t.Fatalf("existing-pen GET: got %d, want 200", rec.Code)
	}
}
