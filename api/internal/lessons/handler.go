package lessons

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"codecamp-ide/api/internal/auth"
	"codecamp-ide/api/internal/store"
)

type Lesson struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Day       int    `json:"day"`
	HTML      string `json:"html"`
	CSS       string `json:"css"`
	JS        string `json:"js"`
	AssetBase string `json:"assetBase"`
}

// --- Built-in catalog (seed source) ---
//
// The catalog and its transforms are no longer read at request time — they're
// the *source* the seeder renders into the DB (see RenderAll). Runtime handlers
// below read fully-rendered lessons from the store.

// Catalog is the seed source's lesson manifest (catalog.json at the source
// root). It is data, not code: operators point the seeder at their own course
// by supplying their own catalog.json + files (see SEED_SOURCE_DIR).
type Catalog struct {
	// Module is the url-safe id used in asset URLs (/api/assets/<module>/...).
	Module  string      `json:"module"`
	Lessons []LessonDef `json:"lessons"`
}

// LessonDef is one catalog entry: a source file (or files) plus optional
// transforms that render it into the final lesson content the camper loads.
type LessonDef struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Day   int    `json:"day"`
	// Source paths, relative to the seed source root.
	HTMLPath string `json:"html,omitempty"`
	CSSPath  string `json:"css,omitempty"`
	JSPath   string `json:"js,omitempty"`
	// Variant + Step let one source file produce multiple cumulative lessons.
	// Step=0 means "use the file as-is"; Step=1..N truncates to the first N
	// sections (see truncateHTML for the variants the engine implements).
	Variant string `json:"variant,omitempty"`
	Step    int    `json:"step,omitempty"`
	// Break injects a deliberate bug into the rendered JS for fix-it lessons:
	// the first occurrence of Find is replaced with Replace. Kept as data so the
	// engine carries no course-specific bug logic.
	Break *Transform `json:"break,omitempty"`
}

// Transform is a single find/replace applied to a lesson's JS at seed time.
type Transform struct {
	Find    string `json:"find"`
	Replace string `json:"replace"`
}

// ParseCatalog decodes a catalog.json manifest, rejecting unknown fields so
// typos in operator-supplied courses surface as errors instead of silent no-ops.
func ParseCatalog(b []byte) (Catalog, error) {
	var c Catalog
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Catalog{}, err
	}
	if c.Module == "" {
		return Catalog{}, errors.New("catalog: module is required")
	}
	return c, nil
}

func itoa(n int) string {
	if n < 0 || n > 9 {
		return "x"
	}
	return string(rune('0' + n))
}

var slugRe = regexp.MustCompile(`^[a-z0-9-]+$`)

type Handler struct {
	store store.Store
}

func NewHandler(s store.Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Get("/{slug}", h.get)
	r.Get("/{slug}/assets", h.listAssets)
	r.Get("/{slug}/snippets", h.listSnippets)
	return r
}

// Summary is the lock-aware lesson listing shape, shared with the admin handler.
type Summary struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Day        int    `json:"day"`
	GroupLabel string `json:"groupLabel"`
	GroupPos   int    `json:"groupPos"`
	Locked     bool   `json:"locked"`
}

// Summaries returns every lesson in the DB with its current lock state.
func (h *Handler) Summaries() []Summary {
	rows, err := h.store.ListLessons()
	if err != nil {
		log.Printf("warn: list lessons failed: %v", err)
		return nil
	}
	locked := h.lockedSlugs()
	out := make([]Summary, 0, len(rows))
	for _, r := range rows {
		out = append(out, Summary{
			Slug: r.Slug, Title: r.Title, Day: r.Day,
			GroupLabel: r.GroupLabel, GroupPos: r.GroupPos, Locked: locked[r.Slug],
		})
	}
	return out
}

// SlugsByDay returns the slugs of every lesson for a day, for bulk lock ops.
func (h *Handler) SlugsByDay(day int) []string {
	rows, err := h.store.ListLessons()
	if err != nil {
		log.Printf("warn: list lessons failed: %v", err)
		return nil
	}
	var out []string
	for _, r := range rows {
		if r.Day == day {
			out = append(out, r.Slug)
		}
	}
	return out
}

// HasSlug reports whether a lesson exists for the slug.
func (h *Handler) HasSlug(slug string) bool {
	_, err := h.store.GetLesson(slug)
	return err == nil
}

// FirstSlug returns the slug of the first lesson by (day, position).
func (h *Handler) FirstSlug() string {
	rows, err := h.store.ListLessons()
	if err != nil || len(rows) == 0 {
		return ""
	}
	return rows[0].Slug
}

// lockedSlugs fetches lock state, treating a store error as "nothing locked"
// so a flaky DB read never blanks the lesson list for students.
func (h *Handler) lockedSlugs() map[string]bool {
	locked, err := h.store.LockedSlugs()
	if err != nil {
		log.Printf("warn: lock lookup failed: %v", err)
		return map[string]bool{}
	}
	return locked
}

func (h *Handler) list(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.Summaries())
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid slug"))
		return
	}
	l, err := h.store.GetLesson(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	// Locked lessons are off-limits to students; instructors bypass so they can
	// prep upcoming material.
	if h.lockedSlugs()[slug] {
		if u, ok := auth.UserFrom(r.Context()); !ok || u.Role != store.RoleInstructor {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "locked", "locked": true})
			return
		}
	}

	writeJSON(w, http.StatusOK, Lesson{
		Slug: l.Slug, Title: l.Title, Day: l.Day,
		HTML: l.HTML, CSS: l.CSS, JS: l.JS, AssetBase: l.AssetBase,
	})
}

// AssetEntry is one file in a lesson's asset tree. Path is relative to the
// lesson (e.g. "assets/space-cat.png"); URL is the public, iframe-loadable path.
type AssetEntry struct {
	Path        string `json:"path"`
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
}

// listAssets returns the asset files a lesson draws from, for the IDE file tree.
func (h *Handler) listAssets(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid slug"))
		return
	}
	l, err := h.store.GetLesson(slug)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("lesson not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	module, baseDir := AssetScope(l.AssetBase)
	infos, err := h.store.ListAssets(module, baseDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]AssetEntry, 0, len(infos))
	for _, a := range infos {
		out = append(out, AssetEntry{
			Path:        strings.TrimPrefix(a.Path, baseDir), // lesson-relative
			URL:         "/api/assets/" + module + "/" + a.Path,
			ContentType: a.ContentType,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// listSnippets returns a lesson's copy-paste snippets (text content included).
// Campers read them in a read-only panel; the content is never interpreted as
// markup, so returning it inline is safe.
func (h *Handler) listSnippets(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !slugRe.MatchString(slug) {
		writeErr(w, http.StatusBadRequest, errors.New("invalid slug"))
		return
	}
	snips, err := h.store.ListSnippets(slug)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, snips)
}

// AssetScope splits a public asset base like "/api/assets/2026/final/" into the
// module ("2026") and the repo-relative dir prefix ("final/").
func AssetScope(assetBase string) (module, baseDir string) {
	s := strings.TrimPrefix(assetBase, "/api/assets/")
	s = strings.Trim(s, "/")
	if s == "" {
		return "", ""
	}
	parts := strings.SplitN(s, "/", 2)
	module = parts[0]
	if len(parts) == 2 && parts[1] != "" {
		baseDir = parts[1] + "/"
	}
	return module, baseDir
}

// --- Seed-time rendering (catalog → final content) ---

// Rendered is a fully-resolved lesson produced from the built-in catalog with
// all transforms applied — exactly the content a camper loads. The seeder
// writes these into the DB.
type Rendered struct {
	Slug       string
	Title      string
	Day        int
	Position   int
	GroupLabel string
	GroupPos   int
	HTML       string
	CSS        string
	JS         string
	AssetBase  string
	Module     string
}

// DefaultGroupLabel is the seeded group name for a day; instructors can rename
// groups afterward. Kept in sync with migration 0003's backfill.
func DefaultGroupLabel(day int) string {
	switch day {
	case 1:
		return "Day 1 — HTML & CSS"
	case 2:
		return "Day 2 — JavaScript"
	default:
		return "Day " + itoa(day)
	}
}

// Render resolves every catalog entry into final lessons, using read(relPath)
// to fetch source bytes. The transforms (normalizeSelfRefs, step truncation,
// deliberate JS bugs) run here so stored content needs no further processing at
// request time. A missing source file resolves to empty.
func (c Catalog) Render(read func(relPath string) ([]byte, error)) []Rendered {
	readStr := func(p string) string {
		if p == "" {
			return ""
		}
		b, err := read(p)
		if err != nil {
			return ""
		}
		return string(b)
	}
	out := []Rendered{}
	posByDay := map[int]int{}
	for _, d := range c.Lessons {
		html := normalizeSelfRefs(readStr(d.HTMLPath))
		css := readStr(d.CSSPath)
		js := readStr(d.JSPath)
		if d.Step > 0 {
			html = truncateHTML(d.Variant, html, d.Step)
		}
		if d.Break != nil && d.Break.Find != "" {
			js = strings.Replace(js, d.Break.Find, d.Break.Replace, 1)
		}
		assetBase := ""
		if d.HTMLPath != "" {
			dir := path.Dir(d.HTMLPath)
			if dir != "" && dir != "." {
				assetBase = "/api/assets/" + c.Module + "/" + dir + "/"
			} else {
				assetBase = "/api/assets/" + c.Module + "/"
			}
		}
		posByDay[d.Day]++
		out = append(out, Rendered{
			Slug: d.Slug, Title: d.Title, Day: d.Day, Position: posByDay[d.Day],
			GroupLabel: DefaultGroupLabel(d.Day), GroupPos: d.Day,
			HTML: html, CSS: css, JS: js, AssetBase: assetBase, Module: c.Module,
		})
	}
	return out
}

// truncateHTML rewrites the body content of a multi-step lesson, keeping only
// the first `step` sections. Unknown variants pass through unchanged.
func truncateHTML(variant, html string, step int) string {
	switch variant {
	case "sectioned":
		// Keep the first N of: <header>, <section class="hero">,
		// <section class="cards-section">, <footer>.
		return truncateSectioned(html, step)
	}
	return html
}

var (
	sectionHeaderRe = regexp.MustCompile(`(?is)<header\b[^>]*>.*?</header>`)
	sectionHeroRe   = regexp.MustCompile(`(?is)<section\b[^>]*class="[^"]*\bhero\b[^"]*"[^>]*>.*?</section>`)
	sectionCardsRe  = regexp.MustCompile(`(?is)<section\b[^>]*class="[^"]*\bcards-section\b[^"]*"[^>]*>.*?</section>`)
	sectionFooterRe = regexp.MustCompile(`(?is)<footer\b[^>]*>.*?</footer>`)
	bodyRe          = regexp.MustCompile(`(?is)(<body\b[^>]*>)(.*?)(</body>)`)
)

func truncateSectioned(html string, step int) string {
	if step >= 4 {
		return html
	}
	header := sectionHeaderRe.FindString(html)
	hero := sectionHeroRe.FindString(html)
	cards := sectionCardsRe.FindString(html)
	footer := sectionFooterRe.FindString(html)

	var sections []string
	var mainInner []string
	if step >= 1 && header != "" {
		sections = append(sections, header)
	}
	if step >= 2 && hero != "" {
		mainInner = append(mainInner, hero)
	}
	if step >= 3 && cards != "" {
		mainInner = append(mainInner, cards)
	}
	if len(mainInner) > 0 {
		sections = append(sections, "<main>\n"+strings.Join(mainInner, "\n")+"\n</main>")
	}
	if step >= 4 && footer != "" {
		sections = append(sections, footer)
	}
	body := strings.Join(sections, "\n")

	if loc := bodyRe.FindStringSubmatchIndex(html); loc != nil {
		return html[:loc[2]] + html[loc[2]:loc[3]] + "\n" + body + "\n" + html[loc[6]:loc[7]] + html[loc[7]:]
	}
	return body
}

// normalizeSelfRefs rewrites a lesson's relative <link rel=stylesheet> and
// <script src> to the canonical editor filenames (styles.css / script.js), so
// the starter HTML correctly links the camper's CSS/JS files. The preview only
// applies CSS/JS when the HTML links them, so these refs must be present.
var (
	linkTag   = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	scriptTag = regexp.MustCompile(`(?is)<script\b[^>]*src=["'][^"']+["'][^>]*></script>`)
	attrRe    = regexp.MustCompile(`(?is)(href|src|rel)\s*=\s*["']([^"']+)["']`)
)

func normalizeSelfRefs(html string) string {
	html = linkTag.ReplaceAllStringFunc(html, func(tag string) string {
		attrs := parseAttrs(tag)
		if strings.EqualFold(attrs["rel"], "stylesheet") && isRelative(attrs["href"]) {
			return `<link rel="stylesheet" href="styles.css">`
		}
		return tag
	})
	html = scriptTag.ReplaceAllStringFunc(html, func(tag string) string {
		attrs := parseAttrs(tag)
		if isRelative(attrs["src"]) {
			return `<script src="script.js"></script>`
		}
		return tag
	})
	return html
}

func parseAttrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		out[strings.ToLower(m[1])] = m[2]
	}
	return out
}

func isRelative(v string) bool {
	if v == "" {
		return false
	}
	switch {
	case strings.HasPrefix(v, "http://"),
		strings.HasPrefix(v, "https://"),
		strings.HasPrefix(v, "//"),
		strings.HasPrefix(v, "data:"),
		strings.HasPrefix(v, "/"):
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
