package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"codecamp-ide/api/internal/admin"
	"codecamp-ide/api/internal/assets"
	"codecamp-ide/api/internal/auth"
	"codecamp-ide/api/internal/lessons"
	"codecamp-ide/api/internal/oidc"
	"codecamp-ide/api/internal/pens"
	"codecamp-ide/api/internal/seed"
	"codecamp-ide/api/internal/store"
	"codecamp-ide/api/internal/users"
	"codecamp-ide/api/migrations"
)

// webroot holds the built web app in production (the Dockerfile copies web/dist
// here before building). A placeholder index.html keeps go:embed happy in dev.
//
//go:embed all:webroot
var webFS embed.FS

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		runServe()
	case "migrate":
		runMigrate()
	case "seed":
		runSeed()
	case "set-password":
		runSetPassword()
	default:
		log.Fatalf("unknown command %q (want: serve | migrate | seed | set-password)", cmd)
	}
}

// mustDB opens Postgres or dies. There is no in-memory fallback anymore: this
// app runs HA in k3s, so every replica must share the same durable store.
func mustDB() *sql.DB {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		log.Fatalf("open postgres: %v", err)
	}
	if err := db.Ping(); err != nil {
		log.Fatalf("ping postgres: %v", err)
	}
	return db
}

func runMigrate() {
	db := mustDB()
	defer db.Close()
	if err := store.Migrate(db, migrations.FS); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	log.Print("migrations applied")
}

func runSeed() {
	db := mustDB()
	defer db.Close()
	if err := store.Migrate(db, migrations.FS); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	force := len(os.Args) > 2 && os.Args[2] == "--force"
	s := store.NewPostgresStore(db)
	seedFn := seed.Run
	if force {
		seedFn = seed.ForceReseed
		log.Print("seed: --force, overwriting existing lessons")
	}
	if err := seedFn(s); err != nil {
		log.Fatalf("seed: %v", err)
	}
	log.Print("seed complete")
}

// runSetPassword is an out-of-band password reset: `app set-password <email>
// <password>`. Works even when you're locked out of the UI; requires DB access,
// so it's never exposed over HTTP.
func runSetPassword() {
	if len(os.Args) != 4 {
		log.Fatal("usage: app set-password <email> <password>")
	}
	email, password := os.Args[2], os.Args[3]
	db := mustDB()
	defer db.Close()
	if err := auth.SetUserPassword(store.NewPostgresStore(db), email, password); err != nil {
		log.Fatalf("set-password: %v", err)
	}
	log.Printf("password updated for %s", email)
}

func runServe() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	db := mustDB()
	defer db.Close()

	// In prod, a PreSync Job runs migrations and pods set RUN_MIGRATIONS=false.
	// In dev (single process) we migrate on boot for convenience.
	if os.Getenv("RUN_MIGRATIONS") != "false" {
		if err := store.Migrate(db, migrations.FS); err != nil {
			log.Fatalf("migrate: %v", err)
		}
	}

	s := store.NewPostgresStore(db)
	promoteAdmins(s)

	// Dev convenience: an empty catalog self-seeds. In prod the seed Job has
	// already populated lessons, so this is a no-op.
	if rows, err := s.ListLessons(); err == nil && len(rows) == 0 {
		log.Print("no lessons in DB — seeding from embedded source")
		if err := seed.Run(s); err != nil {
			log.Printf("warn: seed failed: %v", err)
		}
	}

	penHandler := pens.NewHandler(s)
	lessonHandler := lessons.NewHandler(s)
	userHandler := users.NewHandler(s)
	authHandler := auth.NewHandler(s, sessionTTL())
	adminHandler := admin.NewHandler(s, lessonHandler)
	assetHandler := assets.NewHandler(s)

	// OIDC (optional single sign-on) is enabled only when OIDC_CLIENT_ID is set.
	// Failure to reach the provider degrades to password-only auth rather than
	// crashing the server.
	var oidcHandler *oidc.Handler
	if cfg := oidc.Load(os.Getenv); cfg != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		h, err := oidc.New(ctx, cfg, s, adminEmails(), sessionTTL())
		cancel()
		if err != nil {
			log.Printf("warn: OIDC disabled: %v", err)
		} else {
			oidcHandler = h
			log.Print("OIDC enabled (single sign-on)")
		}
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(10 * time.Second))

	// Deploy fingerprint for the client's update-available check. Computed once
	// at boot from the embedded index.html (see buildVersion).
	build := buildVersion()

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			w.Write([]byte(`{"ok":true}`))
		})
		// The open SPA polls this to learn when a newer build has shipped, so it
		// can prompt the user to reload. no-store so a stale answer can never be
		// cached — that would defeat the whole point.
		r.Get("/version", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"build":"` + build + `"}`))
		})
		r.Mount("/auth", authHandler.Routes())
		if oidcHandler != nil {
			r.Mount("/oidc", oidcHandler.Routes()) // /api/oidc/{login,config}
		}

		// Lesson assets are public: the sandboxed preview iframe loads them and
		// carries no Authorization header.
		r.Mount("/assets", assetHandler.Routes())

		// Public, read-only view of a pen by id, for share links (/s/{id}). No
		// auth — the viewer renders it in a sandboxed iframe, and pens hold no
		// sensitive data. Ids are unguessable-enough for a camp.
		r.Get("/share/{id}", func(w http.ResponseWriter, req *http.Request) {
			p, err := s.Get(chi.URLParam(req, "id"))
			if errors.Is(err, store.ErrNotFound) {
				http.NotFound(w, req)
				return
			}
			if err != nil {
				http.Error(w, "lookup failed", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"title": p.Title, "html": p.HTML, "css": p.CSS,
				"js": p.JS, "assetBase": p.AssetBase,
			})
		})

		// Public showcase gallery: instructor-featured camper work, rendered by
		// the SPA in sandboxed iframes. No auth and no owner emails/names — just
		// the project bodies, like the share endpoint above.
		r.Get("/showcase", func(w http.ResponseWriter, _ *http.Request) {
			pens, err := s.ListFeaturedPens()
			if err != nil {
				http.Error(w, "lookup failed", http.StatusInternalServerError)
				return
			}
			out := make([]map[string]any, 0, len(pens))
			for _, p := range pens {
				out = append(out, map[string]any{
					"id": p.ID, "title": p.Title, "html": p.HTML,
					"css": p.CSS, "js": p.JS, "assetBase": p.AssetBase,
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		})

		// Everything a signed-in camper touches requires a session.
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireAuth(s))
			r.Mount("/lessons", lessonHandler.Routes())
			r.Mount("/users", userHandler.Routes())

			r.Group(func(r chi.Router) {
				r.Use(auth.RequireInstructor)
				r.Mount("/admin", adminHandler.Routes())
				// Legacy unscoped pen CRUD lists every camper's work, so it's
				// instructor-only. Campers use the (user, lesson) routes under
				// /users.
				r.Mount("/pens", penHandler.Routes())
			})
		})
	})

	// OIDC redirect URI lands here (top-level, matching OIDC_REDIRECT_URI's
	// /auth/callback path) — registered before the SPA catch-all.
	if oidcHandler != nil {
		r.Get("/auth/callback", oidcHandler.Callback)
	}

	// Everything else is the embedded web app (SPA).
	r.Handle("/*", spaHandler())

	log.Printf("api listening on :%s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatal(err)
	}
}

// buildVersion is a short, deploy-stable fingerprint of the web build. Because
// the embedded index.html references Vite's content-hashed asset filenames, its
// bytes change on every build that changes any asset — so its hash is an exact
// "which build is this" token, with no ldflags or CI wiring needed. Falls back
// to "dev" when the embed is just the placeholder (local `go run`).
func buildVersion() string {
	b, err := fs.ReadFile(webFS, "webroot/index.html")
	if err != nil {
		return "dev"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:12]
}

// spaHandler serves the embedded web build, falling back to index.html for
// unknown paths so client-side routing works.
func spaHandler() http.Handler {
	sub, err := fs.Sub(webFS, "webroot")
	if err != nil {
		log.Fatalf("web embed: %v", err)
	}
	fileServer := http.FileServer(http.FS(sub))
	index, _ := fs.ReadFile(sub, "index.html")

	serveIndex := func(w http.ResponseWriter) {
		// The HTML entrypoint must never be cached *anywhere*. no-store (not just
		// no-cache) so neither the browser nor any edge/proxy can hold onto a
		// stale shell that still points at a previous deploy's asset hashes — the
		// failure mode where a soft reload kept serving old JS until a hard
		// (cache-bypassing) reload. The shell is ~1 KB, so refetching it on every
		// navigation is free. Pragma/Expires cover HTTP/1.0 proxies that ignore
		// Cache-Control.
		w.Header().Set("Cache-Control", "no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" || p == "index.html" {
			serveIndex(w)
			return
		}
		if f, err := sub.Open(p); err == nil {
			_ = f.Close()
			// Vite content-hashes asset filenames, so they're safe to cache hard.
			if strings.HasPrefix(p, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		// A *missing* file with an extension (e.g. a renamed/old asset hash) is a
		// real 404. Returning index.html here is what let an edge cache store
		// text/html under a .js URL and white-screen every client — never again.
		// no-store so a *transient* rollout 404 (new hash requested before every
		// pod has the new image) can't be negative-cached at the edge and persist.
		if path.Ext(p) != "" {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		// Extension-less path → a client-side route → serve the SPA shell.
		serveIndex(w)
	})
}

// adminEmails parses ADMIN_EMAILS (comma-separated) into a trimmed list.
func adminEmails() []string {
	var out []string
	for _, email := range strings.Split(os.Getenv("ADMIN_EMAILS"), ",") {
		if email = strings.TrimSpace(email); email != "" {
			out = append(out, email)
		}
	}
	return out
}

// promoteAdmins upserts instructor role for every email in ADMIN_EMAILS.
// Emails that haven't registered yet are pre-seeded so the role applies as soon
// as the instructor signs up.
func promoteAdmins(s store.Store) {
	for _, email := range adminEmails() {
		if err := s.PromoteToInstructor(email); err != nil {
			log.Printf("warn: promote %s: %v", email, err)
			continue
		}
		log.Printf("instructor: %s", email)
	}
}

// sessionTTL reads SESSION_TTL (Go duration, e.g. "720h"), defaulting to 30
// days — generous on purpose for a week-long camp.
func sessionTTL() time.Duration {
	if v := os.Getenv("SESSION_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
		log.Printf("warn: invalid SESSION_TTL %q — using default", v)
	}
	return 30 * 24 * time.Hour
}
