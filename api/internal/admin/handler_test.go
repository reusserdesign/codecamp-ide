package admin

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"codecamp-ide/api/internal/lessons"
	"codecamp-ide/api/internal/store"
)

func newTestHandler(t *testing.T) (*Handler, store.Store) {
	t.Helper()
	s := store.NewMemoryStore()
	// Seed lessons across two days so day-lock and listing tests have data.
	for _, l := range []store.LessonRow{
		{Slug: "cosmic-crunchies-1", Title: "Cosmic 1", Day: 1, Position: 1, GroupLabel: "Day 1", GroupPos: 1},
		{Slug: "cosmic-crunchies-2", Title: "Cosmic 2", Day: 1, Position: 2, GroupLabel: "Day 1", GroupPos: 1},
		{Slug: "cereal-catcher", Title: "Cereal Catcher", Day: 2, Position: 1, GroupLabel: "Day 2", GroupPos: 2},
	} {
		if err := s.UpsertLesson(l); err != nil {
			t.Fatal(err)
		}
	}
	lh := lessons.NewHandler(s)
	return NewHandler(s, lh), s
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type adminLesson struct {
	Slug   string `json:"slug"`
	Title  string `json:"title"`
	Day    int    `json:"day"`
	Locked bool   `json:"locked"`
}

func listAdmin(t *testing.T, h http.Handler) []adminLesson {
	t.Helper()
	rec := doJSON(t, h, "GET", "/lessons", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	var out []adminLesson
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestListLessonsWithLockState(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	all := listAdmin(t, r)
	if len(all) == 0 {
		t.Fatal("no lessons listed")
	}
	for _, l := range all {
		if l.Locked {
			t.Fatalf("lesson %s locked on fresh store", l.Slug)
		}
	}

	if err := s.SetLock(all[0].Slug, true); err != nil {
		t.Fatal(err)
	}
	all = listAdmin(t, r)
	if !all[0].Locked {
		t.Fatalf("lesson %s should be locked", all[0].Slug)
	}
}

func TestLockUnlockSingleLesson(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	slug := listAdmin(t, r)[0].Slug

	rec := doJSON(t, r, "PUT", "/lessons/"+slug+"/lock", map[string]bool{"locked": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("lock status = %d body=%s", rec.Code, rec.Body.String())
	}
	locked, _ := s.LockedSlugs()
	if !locked[slug] {
		t.Fatal("slug not locked in store")
	}

	rec = doJSON(t, r, "PUT", "/lessons/"+slug+"/lock", map[string]bool{"locked": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock status = %d", rec.Code)
	}
	locked, _ = s.LockedSlugs()
	if locked[slug] {
		t.Fatal("slug still locked in store")
	}
}

func TestLockUnknownLessonRejected(t *testing.T) {
	h, _ := newTestHandler(t)
	rec := doJSON(t, h.Routes(), "PUT", "/lessons/nope-not-real/lock", map[string]bool{"locked": true})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown lesson status = %d", rec.Code)
	}
}

type testCamperPen struct {
	Lesson    string `json:"lesson"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updatedAt"`
}

type testCamper struct {
	ID       string          `json:"id"`
	Email    string          `json:"email"`
	Username string          `json:"username"`
	Role     string          `json:"role"`
	Pens     []testCamperPen `json:"pens"`
}

// seedCamper creates a student with one saved lesson pen and returns the id.
func seedCamper(t *testing.T, s store.Store, email, lesson, title string) string {
	t.Helper()
	u, err := s.CreateUser(email, "kid", "", store.RoleStudent)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertUserLessonPen(u.ID, lesson, store.Pen{Title: title, HTML: "<h1>hi</h1>"}); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestListCampersWithSavedWork(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	id := seedCamper(t, s, "kid@example.com", "cosmic-crunchies-1", "My Page")

	rec := doJSON(t, r, "GET", "/campers", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list campers status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got []testCamper
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	var found *testCamper
	for i := range got {
		if got[i].ID == id {
			found = &got[i]
		}
	}
	if found == nil {
		t.Fatalf("seeded camper %s not in roster: %+v", id, got)
	}
	if len(found.Pens) != 1 || found.Pens[0].Lesson != "cosmic-crunchies-1" {
		t.Fatalf("camper pens wrong: %+v", found.Pens)
	}
}

func TestCamperRosterPensNeverNull(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	// A user with no saved work must serialize pens as [], not null, or the
	// client crashes mapping over it.
	if _, err := s.CreateUser("empty@example.com", "nobody", "", store.RoleStudent); err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, r, "GET", "/campers", nil)
	var got []testCamper
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	for _, c := range got {
		if c.Pens == nil {
			t.Fatalf("camper %s has null pens", c.Email)
		}
	}
}

func TestGetCamperPen(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	id := seedCamper(t, s, "kid@example.com", "cosmic-crunchies-1", "My Page")

	rec := doJSON(t, r, "GET", "/campers/"+id+"/pens/cosmic-crunchies-1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get pen status = %d body=%s", rec.Code, rec.Body.String())
	}
	var p store.Pen
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.HTML != "<h1>hi</h1>" {
		t.Fatalf("pen html = %q", p.HTML)
	}
}

func TestGetMissingCamperPen(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	id := seedCamper(t, s, "kid@example.com", "cosmic-crunchies-1", "My Page")

	rec := doJSON(t, r, "GET", "/campers/"+id+"/pens/cosmic-crunchies-2", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing pen status = %d", rec.Code)
	}
}

func TestInstructorFixCamperPen(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	id := seedCamper(t, s, "kid@example.com", "cosmic-crunchies-1", "My Page")

	rec := doJSON(t, r, "PUT", "/campers/"+id+"/pens/cosmic-crunchies-1",
		map[string]string{"title": "Fixed", "html": "<h1>fixed</h1>", "css": "", "js": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("fix status = %d body=%s", rec.Code, rec.Body.String())
	}
	saved, err := s.GetUserLessonPen(id, "cosmic-crunchies-1")
	if err != nil {
		t.Fatal(err)
	}
	if saved.HTML != "<h1>fixed</h1>" || saved.Title != "Fixed" {
		t.Fatalf("pen not updated: %+v", saved)
	}
}

func TestCamperPenRejectsBadLesson(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	id := seedCamper(t, s, "kid@example.com", "cosmic-crunchies-1", "My Page")

	rec := doJSON(t, r, "GET", "/campers/"+id+"/pens/Bad_Lesson", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad lesson status = %d", rec.Code)
	}
}

func TestRenameLessonKeepsContent(t *testing.T) {
	h, s := newTestHandler(t)
	// Give the lesson some content so we can confirm rename preserves it.
	l, _ := s.GetLesson("cosmic-crunchies-1")
	l.HTML, l.CSS = "<h1>keep me</h1>", "body{}"
	_ = s.UpsertLesson(l)

	rec := doJSON(t, h.Routes(), "PUT", "/lessons/cosmic-crunchies-1/rename",
		map[string]string{"title": "Renamed Lesson"})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d body=%s", rec.Code, rec.Body.String())
	}
	got, _ := s.GetLesson("cosmic-crunchies-1")
	if got.Title != "Renamed Lesson" {
		t.Fatalf("title = %q", got.Title)
	}
	if got.HTML != "<h1>keep me</h1>" || got.CSS != "body{}" {
		t.Fatalf("rename clobbered content: %+v", got)
	}
}

func TestRenameLessonRejectsEmptyTitle(t *testing.T) {
	h, _ := newTestHandler(t)
	rec := doJSON(t, h.Routes(), "PUT", "/lessons/cosmic-crunchies-1/rename",
		map[string]string{"title": "  "})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestUpdateLessonStarter(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "PUT", "/lessons/cosmic-crunchies-1",
		map[string]string{"title": "Custom", "html": "<h1>new</h1>", "css": "body{}", "js": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d body=%s", rec.Code, rec.Body.String())
	}
	got, err := s.GetLesson("cosmic-crunchies-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.HTML != "<h1>new</h1>" || got.Title != "Custom" {
		t.Fatalf("lesson not updated: %+v", got)
	}
	// Day/position preserved from the original row.
	if got.Day != 1 {
		t.Fatalf("day clobbered: %d", got.Day)
	}
}

func TestUpdateUnknownLessonRejected(t *testing.T) {
	h, _ := newTestHandler(t)
	rec := doJSON(t, h.Routes(), "PUT", "/lessons/nope", map[string]string{"html": "x"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestCreateLesson(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "POST", "/lessons", map[string]any{
		"slug": "day3-intro", "title": "Intro", "groupLabel": "Day 3 — Animations",
		"groupPos": 3, "html": "<h1>hi</h1>",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", rec.Code, rec.Body.String())
	}
	got, err := s.GetLesson("day3-intro")
	if err != nil {
		t.Fatal(err)
	}
	if got.GroupLabel != "Day 3 — Animations" || got.GroupPos != 3 {
		t.Fatalf("group not set: %+v", got)
	}
}

func TestCreateLessonRejectsDuplicateAndBadSlug(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()

	dup := doJSON(t, r, "POST", "/lessons", map[string]any{
		"slug": "cosmic-crunchies-1", "title": "x", "groupLabel": "Day 1", "groupPos": 1,
	})
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicate slug status = %d", dup.Code)
	}
	bad := doJSON(t, r, "POST", "/lessons", map[string]any{
		"slug": "Bad Slug", "title": "x", "groupLabel": "Day 1", "groupPos": 1,
	})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad slug status = %d", bad.Code)
	}
}

func TestDeleteLesson(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "DELETE", "/lessons/cereal-catcher", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", rec.Code)
	}
	if _, err := s.GetLesson("cereal-catcher"); err != store.ErrNotFound {
		t.Fatalf("lesson still present: %v", err)
	}
	if miss := doJSON(t, r, "DELETE", "/lessons/nope", nil); miss.Code != http.StatusNotFound {
		t.Fatalf("delete missing status = %d", miss.Code)
	}
}

func TestReorderLessons(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	// Day 1 has cosmic-crunchies-1 (pos1) then -2 (pos2); swap them.
	rec := doJSON(t, r, "PUT", "/lessons/reorder", map[string]any{
		"slugs": []string{"cosmic-crunchies-2", "cosmic-crunchies-1"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("reorder status = %d body=%s", rec.Code, rec.Body.String())
	}
	a, _ := s.GetLesson("cosmic-crunchies-2")
	b, _ := s.GetLesson("cosmic-crunchies-1")
	if a.Position != 1 || b.Position != 2 {
		t.Fatalf("positions not swapped: -2=%d -1=%d", a.Position, b.Position)
	}
}

func TestUploadAndDeleteLessonAsset(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	// Multipart upload of a tiny PNG-ish blob to a lesson with no asset base.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "My Logo.png")
	fw.Write([]byte{0x89, 0x50, 0x4e, 0x47, 1, 2, 3})
	mw.Close()

	req := httptest.NewRequest("POST", "/lessons/cosmic-crunchies-1/assets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d body=%s", rec.Code, rec.Body.String())
	}
	var up struct{ Path, URL, ContentType string }
	json.NewDecoder(rec.Body).Decode(&up)
	if up.Path != "My-Logo.png" {
		t.Fatalf("sanitized name = %q", up.Path) // space → dash
	}

	// Lesson with no base got one assigned, and the asset is stored + listable.
	l, _ := s.GetLesson("cosmic-crunchies-1")
	if l.AssetBase != "/api/assets/uploads/cosmic-crunchies-1/" {
		t.Fatalf("asset base not set: %q", l.AssetBase)
	}
	got, err := s.GetAsset("uploads", "cosmic-crunchies-1/My-Logo.png")
	if err != nil || len(got.Bytes) != 7 {
		t.Fatalf("asset not stored: err=%v bytes=%d", err, len(got.Bytes))
	}

	// Delete it.
	del := doJSON(t, r, "DELETE", "/lessons/cosmic-crunchies-1/assets?path=My-Logo.png", nil)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", del.Code)
	}
	if _, err := s.GetAsset("uploads", "cosmic-crunchies-1/My-Logo.png"); err != store.ErrNotFound {
		t.Fatalf("asset still present: %v", err)
	}
}

func TestUploadAssetIntoFolder(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("folder", "assets/../backgrounds/") // traversal attempt + trailing slash
	fw, _ := mw.CreateFormFile("file", "sky.png")
	fw.Write([]byte{0x89, 0x50, 0x4e, 0x47})
	mw.Close()

	req := httptest.NewRequest("POST", "/lessons/cosmic-crunchies-1/assets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d body=%s", rec.Code, rec.Body.String())
	}
	var up struct{ Path string }
	json.NewDecoder(rec.Body).Decode(&up)
	if up.Path != "assets/backgrounds/sky.png" { // ".." dropped, nesting kept
		t.Fatalf("nested path = %q", up.Path)
	}
	if _, err := s.GetAsset("uploads", "cosmic-crunchies-1/assets/backgrounds/sky.png"); err != nil {
		t.Fatalf("nested asset not stored: %v", err)
	}
}

func TestUploadAssetRejectsScriptableTypes(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()

	for _, name := range []string{"evil.html", "evil.svg", "evil.js"} {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", name)
		fw.Write([]byte("<script>alert(1)</script>"))
		mw.Close()
		req := httptest.NewRequest("POST", "/lessons/cosmic-crunchies-1/assets", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s should be rejected, got %d", name, rec.Code)
		}
	}
}

func TestRenameGroup(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "PUT", "/groups", map[string]any{
		"from": "Day 1", "to": "Day 1 — Web Basics", "position": 1,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d body=%s", rec.Code, rec.Body.String())
	}
	got, _ := s.GetLesson("cosmic-crunchies-1")
	if got.GroupLabel != "Day 1 — Web Basics" {
		t.Fatalf("group not renamed: %q", got.GroupLabel)
	}
}

func TestBulkDayLock(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()
	all := listAdmin(t, r)

	rec := doJSON(t, r, "PUT", "/days/1/lock", map[string]bool{"locked": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("day lock status = %d body=%s", rec.Code, rec.Body.String())
	}
	locked, _ := s.LockedSlugs()
	for _, l := range all {
		if l.Day == 1 && !locked[l.Slug] {
			t.Fatalf("day-1 lesson %s not locked", l.Slug)
		}
		if l.Day == 2 && locked[l.Slug] {
			t.Fatalf("day-2 lesson %s wrongly locked", l.Slug)
		}
	}

	rec = doJSON(t, r, "PUT", "/days/1/lock", map[string]bool{"locked": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("day unlock status = %d", rec.Code)
	}
	locked, _ = s.LockedSlugs()
	if len(locked) != 0 {
		t.Fatalf("locks remain after unlock: %v", locked)
	}
}

func TestResetCamperPasswordClearsHash(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	u, err := s.CreateUser("kid@example.com", "kid", "existing-hash", store.RoleStudent)
	if err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, r, "POST", "/campers/"+u.ID+"/reset-password", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("reset status = %d body=%s", rec.Code, rec.Body.String())
	}

	got, err := s.GetUserByEmail("kid@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if got.PasswordHash != "" {
		t.Fatalf("password hash not cleared: %q", got.PasswordHash)
	}
}

func TestResetCamperPasswordUnknownUser(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "POST", "/campers/does-not-exist/reset-password", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}
