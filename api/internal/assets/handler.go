// Package assets serves binary lesson assets from the DB. Mounted publicly
// (no auth) because the sandboxed preview iframe loads these and carries no
// Authorization header. Assets are immutable per deploy, so they're cached hard.
package assets

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"codecamp-ide/api/internal/store"
)

type Handler struct {
	store store.Store
}

func NewHandler(s store.Store) *Handler { return &Handler{store: s} }

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	// /{module}/<path...> — path may contain slashes.
	r.Get("/{module}/*", h.get)
	return r
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	module := chi.URLParam(r, "module")
	path := chi.URLParam(r, "*")
	a, err := h.store.GetAsset(module, path)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "asset lookup failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", a.ContentType)
	// Don't let the browser sniff a non-HTML asset as HTML (XSS defense); assets
	// are inert media stored under a strict upload allowlist.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The preview/share iframes are sandboxed without allow-same-origin, so their
	// origin is "null". CSS @font-face fetches are always CORS-mode, so without
	// this header custom fonts fail in the preview ("blocked by CORS policy").
	// Assets are public, immutable, and served without credentials — wildcard is
	// safe (and required: a null origin can't be echoed back with credentials).
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(a.Bytes)
}
