package admin

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func uploadSnippet(t *testing.T, r http.Handler, slug, folder, filename string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if folder != "" {
		mw.WriteField("folder", folder)
	}
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(body)
	mw.Close()
	req := httptest.NewRequest("POST", "/lessons/"+slug+"/snippets", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestUploadSnippetReadsTextAndInfersLanguage(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := uploadSnippet(t, r, "cosmic-crunchies-1", "buttons", "hero.html",
		[]byte("<button class=\"hero\">Go</button>"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d body=%s", rec.Code, rec.Body.String())
	}

	snips, err := s.ListSnippets("cosmic-crunchies-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(snips) != 1 {
		t.Fatalf("want 1 snippet, got %d", len(snips))
	}
	got := snips[0]
	if got.Language != "html" || got.Folder != "buttons" || got.Name != "hero.html" {
		t.Fatalf("bad metadata: %+v", got)
	}
	if got.Content != `<button class="hero">Go</button>` {
		t.Fatalf("content not stored verbatim: %q", got.Content)
	}
}

func TestUploadSnippetRejectsUnsupportedType(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()
	rec := uploadSnippet(t, r, "cosmic-crunchies-1", "", "thing.exe", []byte("MZ..."))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for .exe, got %d", rec.Code)
	}
}

func TestUploadSnippetRejectsBinary(t *testing.T) {
	h, _ := newTestHandler(t)
	r := h.Routes()
	// .html extension but binary content (NUL byte) — must be rejected.
	rec := uploadSnippet(t, r, "cosmic-crunchies-1", "", "evil.html",
		[]byte{0x3c, 0x68, 0x74, 0x6d, 0x6c, 0x00, 0xff, 0xfe})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for binary, got %d", rec.Code)
	}
}

func TestDeleteSnippet(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	uploadSnippet(t, r, "cosmic-crunchies-1", "", "a.css", []byte("*{margin:0}"))
	snips, _ := s.ListSnippets("cosmic-crunchies-1")
	if len(snips) != 1 {
		t.Fatalf("setup: want 1, got %d", len(snips))
	}

	del := doJSON(t, r, "DELETE", "/lessons/cosmic-crunchies-1/snippets?id="+snips[0].ID, nil)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", del.Code)
	}
	if got, _ := s.ListSnippets("cosmic-crunchies-1"); len(got) != 0 {
		t.Fatalf("snippet not deleted, %d remain", len(got))
	}
}
