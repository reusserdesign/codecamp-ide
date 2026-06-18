package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"codecamp-ide/api/internal/lessons"
	"codecamp-ide/api/internal/store"
)

// maxAssetBytes caps a single uploaded asset (stored as a DB bytea row).
const maxAssetBytes = 5 << 20 // 5 MB

// allowedAssetTypes maps accepted extensions to a server-chosen content type.
// Deliberately inert media only — no svg/html/xml/js (script execution risk).
var allowedAssetTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".ico": "image/x-icon",
	".bmp": "image/bmp", ".avif": "image/avif",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg",
	".mp4": "video/mp4", ".webm": "video/webm",
	".pdf": "application/pdf",
}

var slugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

// Handler exposes instructor-only lesson lock controls. Mount it behind
// auth.RequireAuth + auth.RequireInstructor.
type Handler struct {
	store   store.Store
	lessons *lessons.Handler
}

func NewHandler(s store.Store, lh *lessons.Handler) *Handler {
	return &Handler{store: s, lessons: lh}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/lessons", h.listLessons)
	r.Post("/lessons", h.createLesson)
	r.Put("/lessons/{slug}/lock", h.setLessonLock)
	r.Put("/lessons/{slug}", h.updateLesson)
	r.Put("/lessons/{slug}/rename", h.renameLesson)
	r.Delete("/lessons/{slug}", h.deleteLesson)
	r.Put("/lessons/reorder", h.reorderLessons)
	r.Post("/lessons/{slug}/assets", h.uploadAsset)
	r.Delete("/lessons/{slug}/assets", h.deleteAsset)
	r.Post("/lessons/{slug}/snippets", h.uploadSnippet)
	r.Delete("/lessons/{slug}/snippets", h.deleteSnippet)
	r.Put("/groups", h.renameGroup)
	r.Put("/days/{day}/lock", h.setDayLock)

	// Camper roster + remote view/fix of saved work.
	r.Get("/campers", h.listCampers)
	r.Get("/campers/{userID}/pens/{lesson}", h.getCamperPen)
	r.Put("/campers/{userID}/pens/{lesson}", h.fixCamperPen)
	r.Post("/campers/{userID}/reset-password", h.resetCamperPassword)

	// Showcase: star/unstar a camper's pen for the public gallery.
	r.Put("/pens/{id}/feature", h.featurePen)

	// Runtime flags (currently just signup pause).
	r.Get("/settings", h.getSettings)
	r.Put("/settings", h.updateSettings)
	return r
}

// settings is the instructor-facing runtime config blob.
type settings struct {
	SignupPaused bool `json:"signupPaused"`
}

func (h *Handler) getSettings(w http.ResponseWriter, _ *http.Request) {
	paused, _ := h.store.GetSetting(store.SettingSignupPaused)
	writeJSON(w, http.StatusOK, settings{SignupPaused: paused == "true"})
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var req settings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	val := "false"
	if req.SignupPaused {
		val = "true"
	}
	if err := h.store.SetSetting(store.SettingSignupPaused, val); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// featurePen stars or unstars a pen (by id) for the public /showcase gallery.
func (h *Handler) featurePen(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Featured bool `json:"featured"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := h.store.SetPenFeatured(id, req.Featured); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// camperPen is the per-lesson summary shown in the roster — no code bodies,
// just enough to spot who saved what and when.
type camperPen struct {
	ID        string    `json:"id"`
	Lesson    string    `json:"lesson"`
	Title     string    `json:"title"`
	Featured  bool      `json:"featured"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type camper struct {
	ID       string      `json:"id"`
	Email    string      `json:"email"`
	Username string      `json:"username"`
	Role     string      `json:"role"`
	Pens     []camperPen `json:"pens"`
}

// listCampers joins the user roster with every saved (owner, lesson) pen so an
// instructor can see all the work created across the camp at a glance.
func (h *Handler) listCampers(w http.ResponseWriter, _ *http.Request) {
	users, err := h.store.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	pens, err := h.store.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	byOwner := make(map[string][]camperPen)
	for _, p := range pens {
		if p.OwnerID == "" || p.Lesson == "" {
			continue // skip legacy share-by-link pens with no owner/lesson
		}
		byOwner[p.OwnerID] = append(byOwner[p.OwnerID],
			camperPen{ID: p.ID, Lesson: p.Lesson, Title: p.Title, Featured: p.Featured, UpdatedAt: p.UpdatedAt})
	}
	out := make([]camper, 0, len(users))
	for _, u := range users {
		pens := byOwner[u.ID]
		if pens == nil {
			pens = []camperPen{} // serialize as [] not null so the client can map over it
		}
		out = append(out, camper{
			ID: u.ID, Email: u.Email, Username: u.Username, Role: u.Role,
			Pens: pens,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getCamperPen(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userID")
	lesson := chi.URLParam(r, "lesson")
	if !slugRe.MatchString(lesson) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid lesson"))
		return
	}
	p, err := h.store.GetUserLessonPen(userID, lesson)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// fixCamperPen lets an instructor overwrite a camper's saved work for one
// lesson — the "remotely fix things" path. Owner and lesson come from the URL,
// so the body's code fields are all that's applied.
func (h *Handler) fixCamperPen(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userID")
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

// resetCamperPassword clears a camper's password — the instructor-mediated
// forgot-password path (there's no email/self-serve reset). The account becomes
// passwordless, so the camper's next sign-in is routed through the set-password
// step and they pick a new password themselves; nothing has to be handed out.
func (h *Handler) resetCamperPassword(w http.ResponseWriter, r *http.Request) {
	userID := chi.URLParam(r, "userID")
	if err := h.store.SetPasswordHash(userID, ""); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listLessons(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.lessons.Summaries())
}

type lockReq struct {
	Locked bool `json:"locked"`
}

func (h *Handler) setLessonLock(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !h.lessons.HasSlug(slug) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	var req lockReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := h.store.SetLock(slug, req.Locked); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slug": slug, "locked": req.Locked})
}

type lessonContentReq struct {
	Title string `json:"title"`
	HTML  string `json:"html"`
	CSS   string `json:"css"`
	JS    string `json:"js"`
}

// updateLesson overwrites a lesson's starter content. This is what every camper
// who hasn't saved their own pen for the lesson will load, so instructors can
// prep/customize lessons before campers arrive. Day/position/assetBase are
// preserved from the existing row.
func (h *Handler) updateLesson(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	existing, err := h.store.GetLesson(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var req lessonContentReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	existing.Title = req.Title
	existing.HTML = req.HTML
	existing.CSS = req.CSS
	existing.JS = req.JS
	if err := h.store.UpsertLesson(existing); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

// renameLesson changes only a lesson's display title, preserving its code,
// group, and slug (the slug is the stable id used by pens/URLs/assets).
func (h *Handler) renameLesson(w http.ResponseWriter, r *http.Request) {
	existing, err := h.store.GetLesson(chi.URLParam(r, "slug"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("title is required"))
		return
	}
	existing.Title = strings.TrimSpace(req.Title)
	if err := h.store.UpsertLesson(existing); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slug": existing.Slug, "title": existing.Title})
}

type createLessonReq struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	GroupLabel string `json:"groupLabel"`
	GroupPos   int    `json:"groupPos"`
	HTML       string `json:"html"`
	CSS        string `json:"css"`
	JS         string `json:"js"`
	// AssetBase lets a duplicated lesson share the source's asset scope so the
	// copied HTML's relative image refs (e.g. assets/x.png) still resolve.
	// Blank for a from-scratch lesson — its first upload assigns one.
	AssetBase string `json:"assetBase"`
}

// createLesson adds a new lesson (and, implicitly, a new group when groupLabel
// is new). Position auto-assigns to the end of its group.
func (h *Handler) createLesson(w http.ResponseWriter, r *http.Request) {
	var req createLessonReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !slugRe.MatchString(req.Slug) {
		writeErr(w, http.StatusBadRequest, errors.New("slug must be lowercase letters, numbers, and dashes"))
		return
	}
	if strings.TrimSpace(req.Title) == "" || strings.TrimSpace(req.GroupLabel) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("title and group are required"))
		return
	}
	if _, err := h.store.GetLesson(req.Slug); err == nil {
		writeErr(w, http.StatusConflict, errors.New("a lesson with that slug already exists"))
		return
	}
	// Place it at the end of its group.
	rows, err := h.store.ListLessons()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	pos := 0
	for _, l := range rows {
		if l.GroupLabel == req.GroupLabel && l.Position >= pos {
			pos = l.Position + 1
		}
	}
	row := store.LessonRow{
		Slug: req.Slug, Title: req.Title, Day: req.GroupPos, Position: pos,
		GroupLabel: req.GroupLabel, GroupPos: req.GroupPos,
		HTML: req.HTML, CSS: req.CSS, JS: req.JS, AssetBase: req.AssetBase,
	}
	if err := h.store.UpsertLesson(row); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, row)
}

// uploadAsset stores an instructor-uploaded file as a lesson asset. It's saved
// under the lesson's asset namespace so it shows up in the camper file tree and
// resolves relative to the preview's <base>. A lesson with no asset base yet
// (custom lessons) gets one assigned: /api/assets/uploads/<slug>/.
func (h *Handler) uploadAsset(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	lesson, err := h.store.GetLesson(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxAssetBytes+(1<<20))
	if err := r.ParseMultipartForm(maxAssetBytes); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("upload too large or malformed"))
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("missing file"))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAssetBytes+1))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("empty file"))
		return
	}
	if len(data) > maxAssetBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("file exceeds 5 MB"))
		return
	}
	name := safeFilename(hdr.Filename)
	if name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("invalid filename"))
		return
	}
	// Server decides the content type from an allowlist of inert media — never
	// trust the client header. SVG/HTML/XML are excluded: they can carry script
	// and, served same-origin, would execute on our origin (session theft).
	ct, ok := allowedAssetTypes[strings.ToLower(filepath.Ext(name))]
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("unsupported file type (allowed: images, fonts, audio, video, pdf)"))
		return
	}
	// Defense in depth: reject bytes that sniff as markup even with a safe ext.
	if sniff := http.DetectContentType(data); strings.Contains(sniff, "html") || strings.Contains(sniff, "xml") {
		writeErr(w, http.StatusBadRequest, errors.New("file content looks like markup/script"))
		return
	}

	// Optional target subfolder under the lesson (e.g. "assets/backgrounds"),
	// sanitized per segment so it can't escape the lesson's asset dir.
	subDir := safeSubdir(r.FormValue("folder"))

	module, dir := lessons.AssetScope(lesson.AssetBase)
	if module == "" {
		// First asset for a lesson without a base — give it a dedicated one.
		module, dir = "uploads", slug+"/"
		lesson.AssetBase = "/api/assets/uploads/" + slug + "/"
		if err := h.store.UpsertLesson(lesson); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	rel := subDir + name // lesson-relative path, e.g. assets/backgrounds/sky.png
	full := dir + rel
	if err := h.store.UpsertAsset(store.Asset{Module: module, Path: full, ContentType: ct, Bytes: data}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"path": rel, "url": "/api/assets/" + module + "/" + full, "contentType": ct,
	})
}

// safeSubdir reduces a user-supplied folder to a clean relative path: each
// segment is sanitized (no traversal, safe chars), empties/dots dropped, and a
// trailing slash added. Empty input → "" (lesson root).
func safeSubdir(s string) string {
	var clean []string
	for _, seg := range strings.Split(s, "/") {
		if p := safeFilename(seg); p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	return strings.Join(clean, "/") + "/"
}

// deleteAsset removes a lesson asset by its lesson-relative path (?path=).
func (h *Handler) deleteAsset(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	lesson, err := h.store.GetLesson(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	rel := r.URL.Query().Get("path")
	if rel == "" || strings.Contains(rel, "..") {
		writeErr(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	module, dir := lessons.AssetScope(lesson.AssetBase)
	if module == "" {
		writeErr(w, http.StatusNotFound, errors.New("lesson has no assets"))
		return
	}
	if err := h.store.DeleteAsset(module, dir+rel); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("asset not found"))
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// maxSnippetBytes caps a single uploaded snippet's text.
const maxSnippetBytes = 256 << 10 // 256 KB

// snippetLangByExt maps a snippet file extension to a highlight language. Only
// text formats — snippets are shown read-only and copied, never executed, so
// (unlike served assets) HTML/CSS/JS are fine to store as inert text.
var snippetLangByExt = map[string]string{
	".html": "html", ".htm": "html",
	".css": "css",
	".js":  "js", ".mjs": "js",
	".txt": "txt",
}

// uploadSnippet stores an instructor-uploaded code file as a copy-paste snippet
// (text in the DB, never a served same-origin file).
func (h *Handler) uploadSnippet(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if _, err := h.store.GetLesson(slug); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSnippetBytes+(1<<20))
	if err := r.ParseMultipartForm(maxSnippetBytes); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("upload too large or malformed"))
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("missing file"))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSnippetBytes+1))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("empty file"))
		return
	}
	if len(data) > maxSnippetBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("snippet exceeds 256 KB"))
		return
	}
	name := safeFilename(hdr.Filename)
	if name == "" {
		writeErr(w, http.StatusBadRequest, errors.New("invalid filename"))
		return
	}
	lang, ok := snippetLangByExt[strings.ToLower(filepath.Ext(name))]
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("unsupported type (allowed: .html, .css, .js, .txt)"))
		return
	}
	// Must be real text — reject binary masquerading as a snippet. A NUL byte is
	// the simplest reliable binary tell; also require valid UTF-8.
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		writeErr(w, http.StatusBadRequest, errors.New("file is not valid UTF-8 text"))
		return
	}
	folder := strings.TrimSuffix(safeSubdir(r.FormValue("folder")), "/")
	saved, err := h.store.UpsertSnippet(store.Snippet{
		LessonSlug: slug, Folder: folder, Name: name, Language: lang, Content: string(data),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, saved)
}

func (h *Handler) deleteSnippet(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing id"))
		return
	}
	if err := h.store.DeleteSnippet(id); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("snippet not found"))
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// safeFilename reduces an uploaded filename to a safe base name (no directories,
// only [A-Za-z0-9._-]).
func safeFilename(name string) string {
	name = filepath.Base(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), ".-")
}

func (h *Handler) deleteLesson(w http.ResponseWriter, r *http.Request) {
	err := h.store.DeleteLesson(chi.URLParam(r, "slug"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type reorderReq struct {
	Slugs []string `json:"slugs"`
}

// reorderLessons assigns positions 1..N to the given slugs in order. The client
// sends a single group's lessons in their desired order.
func (h *Handler) reorderLessons(w http.ResponseWriter, r *http.Request) {
	var req reorderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for i, slug := range req.Slugs {
		if err := h.store.SetLessonPosition(slug, i+1); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"reordered": len(req.Slugs)})
}

type renameGroupReq struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Position int    `json:"position"`
}

// renameGroup relabels/repositions every lesson in a group — for renaming or
// reordering a group (e.g. splitting or retitling "Day 2").
func (h *Handler) renameGroup(w http.ResponseWriter, r *http.Request) {
	var req renameGroupReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(req.From) == "" || strings.TrimSpace(req.To) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("from and to are required"))
		return
	}
	if err := h.store.RenameGroup(req.From, req.To, req.Position); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"from": req.From, "to": req.To, "position": req.Position})
}

func (h *Handler) setDayLock(w http.ResponseWriter, r *http.Request) {
	day, err := strconv.Atoi(chi.URLParam(r, "day"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("invalid day"))
		return
	}
	slugs := h.lessons.SlugsByDay(day)
	if len(slugs) == 0 {
		writeErr(w, http.StatusNotFound, errors.New("no lessons for day"))
		return
	}
	var req lockReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	for _, slug := range slugs {
		if err := h.store.SetLock(slug, req.Locked); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"day": day, "locked": req.Locked, "affected": slugs})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
