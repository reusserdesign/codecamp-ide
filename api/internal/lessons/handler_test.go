package lessons

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"codecamp-ide/api/internal/auth"
	"codecamp-ide/api/internal/store"
)

func newTestHandler(t *testing.T) (*Handler, store.Store) {
	t.Helper()
	s := store.NewMemoryStore()
	// Seed a couple of lessons across two days so list/lock/day tests have data
	// without touching the filesystem or the seed package (which imports us).
	seedLessons := []store.LessonRow{
		{Slug: "cosmic-crunchies-1", Title: "Cosmic 1", Day: 1, Position: 1, GroupLabel: "Day 1", GroupPos: 1, HTML: "<h1>1</h1>", AssetBase: "/api/assets/2026/final/"},
		{Slug: "cosmic-crunchies-2", Title: "Cosmic 2", Day: 1, Position: 2, GroupLabel: "Day 1", GroupPos: 1, HTML: "<h1>2</h1>", AssetBase: "/api/assets/2026/final/"},
		{Slug: "cereal-catcher", Title: "Cereal Catcher", Day: 2, Position: 1, GroupLabel: "Day 2", GroupPos: 2, HTML: "<h1>game</h1>", AssetBase: "/api/assets/2026/advanced/"},
	}
	for _, l := range seedLessons {
		if err := s.UpsertLesson(l); err != nil {
			t.Fatal(err)
		}
	}
	return NewHandler(s), s
}

func get(t *testing.T, h http.Handler, path string, u *store.User) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	if u != nil {
		req = req.WithContext(auth.WithUser(req.Context(), *u))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestListIncludesLockedFlag(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := get(t, r, "/", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var out []struct {
		Slug   string `json:"slug"`
		Locked bool   `json:"locked"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("no lessons")
	}

	if err := s.SetLock(out[0].Slug, true); err != nil {
		t.Fatal(err)
	}
	rec = get(t, r, "/", nil)
	out = out[:0]
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out[0].Locked {
		t.Fatalf("lesson %s should report locked", out[0].Slug)
	}
}

func TestGetLockedLesson(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	slug := h.FirstSlug()
	if err := s.SetLock(slug, true); err != nil {
		t.Fatal(err)
	}

	student := store.User{ID: "s1", Role: store.RoleStudent}
	instructor := store.User{ID: "i1", Role: store.RoleInstructor}

	// student → 403
	rec := get(t, r, "/"+slug, &student)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("student locked status = %d", rec.Code)
	}
	var body map[string]any
	_ = json.NewDecoder(rec.Body).Decode(&body)
	if body["error"] != "locked" {
		t.Fatalf("locked error body: %v", body)
	}

	// instructor bypasses lock
	rec = get(t, r, "/"+slug, &instructor)
	if rec.Code != http.StatusOK {
		t.Fatalf("instructor locked status = %d body=%s", rec.Code, rec.Body.String())
	}

	// unlocked → student can open again
	if err := s.SetLock(slug, false); err != nil {
		t.Fatal(err)
	}
	rec = get(t, r, "/"+slug, &student)
	if rec.Code != http.StatusOK {
		t.Fatalf("student unlocked status = %d", rec.Code)
	}
}

func TestListLessonAssets(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	// cosmic-crunchies-1 has assetBase /api/assets/2026/final/. Store an asset
	// under that prefix and one outside it.
	for _, a := range []store.Asset{
		{Module: "2026", Path: "final/assets/space-cat.png", ContentType: "image/png", Bytes: []byte{1}},
		{Module: "2026", Path: "advanced/other.png", ContentType: "image/png", Bytes: []byte{1}},
	} {
		if err := s.UpsertAsset(a); err != nil {
			t.Fatal(err)
		}
	}

	rec := get(t, r, "/cosmic-crunchies-1/assets", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var out []struct {
		Path string `json:"path"`
		URL  string `json:"url"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("want 1 asset under final/, got %d: %+v", len(out), out)
	}
	if out[0].Path != "assets/space-cat.png" {
		t.Fatalf("lesson-relative path = %q", out[0].Path)
	}
	if out[0].URL != "/api/assets/2026/final/assets/space-cat.png" {
		t.Fatalf("url = %q", out[0].URL)
	}
}

func TestSlugsByDay(t *testing.T) {
	h, _ := newTestHandler(t)
	day1 := h.SlugsByDay(1)
	day2 := h.SlugsByDay(2)
	if len(day1) == 0 || len(day2) == 0 {
		t.Fatalf("day1=%v day2=%v", day1, day2)
	}
	for _, s := range day1 {
		for _, s2 := range day2 {
			if s == s2 {
				t.Fatalf("slug %s in both days", s)
			}
		}
	}
}
