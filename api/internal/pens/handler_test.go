package pens

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"codecamp-ide/api/internal/store"
)

func newTestServer() http.Handler {
	return NewHandler(store.NewMemoryStore()).Routes()
}

func TestCreateAndGetPen(t *testing.T) {
	h := newTestServer()

	body := `{"title":"hello","html":"<h1>hi</h1>","css":"h1{color:red}","js":"console.log(1)"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("create: want 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	var created store.Pen
	if err := json.NewDecoder(rec.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected generated id")
	}
	if created.Title != "hello" {
		t.Fatalf("title: want hello, got %q", created.Title)
	}

	req = httptest.NewRequest(http.MethodGet, "/"+created.ID, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("get: want 200, got %d", rec.Code)
	}
}

func TestUpdatePen(t *testing.T) {
	h := newTestServer()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/",
		strings.NewReader(`{"title":"a"}`)))
	var p store.Pen
	_ = json.NewDecoder(rec.Body).Decode(&p)

	body, _ := json.Marshal(store.Pen{Title: "b", HTML: "<p>x</p>"})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/"+p.ID, bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("update: want 200, got %d", rec.Code)
	}
	var updated store.Pen
	_ = json.NewDecoder(rec.Body).Decode(&updated)
	if updated.Title != "b" || updated.HTML != "<p>x</p>" {
		t.Fatalf("update did not persist: %+v", updated)
	}
}

func TestGetMissingPen(t *testing.T) {
	h := newTestServer()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}
