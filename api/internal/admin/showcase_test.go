package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"codecamp-ide/api/internal/store"
)

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v (body: %s)", err, rec.Body.String())
	}
	return v
}

func TestSettingsToggle(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()

	// Defaults to not-paused.
	rec := doJSON(t, r, "GET", "/settings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get settings = %d", rec.Code)
	}
	if got := decode[settings](t, rec); got.SignupPaused {
		t.Fatal("signup should default to not paused")
	}

	// Pause, then read back.
	rec = doJSON(t, r, "PUT", "/settings", settings{SignupPaused: true})
	if rec.Code != http.StatusOK {
		t.Fatalf("put settings = %d", rec.Code)
	}
	rec = doJSON(t, r, "GET", "/settings", nil)
	if got := decode[settings](t, rec); !got.SignupPaused {
		t.Fatal("signup should be paused after PUT")
	}
}

func TestFeaturePenToggle(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	u, err := s.CreateUser("kid@camp.test", "kid", "", store.RoleStudent)
	if err != nil {
		t.Fatal(err)
	}
	pen, err := s.UpsertUserLessonPen(u.ID, "cosmic-crunchies-1", store.Pen{Title: "Mine"})
	if err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, r, "PUT", "/pens/"+pen.ID+"/feature", map[string]bool{"featured": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("feature = %d body=%s", rec.Code, rec.Body.String())
	}
	if featured, _ := s.ListFeaturedPens(); len(featured) != 1 {
		t.Fatalf("want 1 featured, got %d", len(featured))
	}

	// Unstar.
	doJSON(t, r, "PUT", "/pens/"+pen.ID+"/feature", map[string]bool{"featured": false})
	if featured, _ := s.ListFeaturedPens(); len(featured) != 0 {
		t.Fatalf("want 0 featured after unstar, got %d", len(featured))
	}
}

func TestFeatureMissingPen(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()
	rec := doJSON(t, r, "PUT", "/pens/nope/feature", map[string]bool{"featured": true})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("feature missing pen = %d (want 404)", rec.Code)
	}
}
