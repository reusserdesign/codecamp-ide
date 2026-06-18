package assets

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"codecamp-ide/api/internal/store"
)

func TestServesAssetBytes(t *testing.T) {
	s := store.NewMemoryStore()
	if err := s.UpsertAsset(store.Asset{
		Module: "2026", Path: "final/assets/x.png",
		ContentType: "image/png", Bytes: []byte{0x89, 0x50, 0x4e, 0x47},
	}); err != nil {
		t.Fatal(err)
	}
	r := NewHandler(s).Routes()

	req := httptest.NewRequest("GET", "/2026/final/assets/x.png", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type = %q", ct)
	}
	if rec.Header().Get("Cache-Control") == "" {
		t.Fatal("missing cache-control")
	}
	// CORS wildcard is required so the null-origin sandboxed preview iframe can
	// load fonts (CSS @font-face is always fetched in CORS mode).
	if acao := rec.Header().Get("Access-Control-Allow-Origin"); acao != "*" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want *", acao)
	}
	if rec.Body.Len() != 4 {
		t.Fatalf("body len = %d", rec.Body.Len())
	}
}

func TestMissingAssetIs404(t *testing.T) {
	r := NewHandler(store.NewMemoryStore()).Routes()
	req := httptest.NewRequest("GET", "/2026/nope.png", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
}
