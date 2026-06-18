package admin

import (
	"net/http"
	"testing"
)

// A duplicated lesson must carry over assetBase, or the copied HTML's relative
// image refs (assets/x.png) resolve against the wrong scope and 404.
func TestCreateLessonCopiesAssetBase(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "POST", "/lessons", map[string]any{
		"slug":       "final-copy",
		"title":      "Final (copy)",
		"groupLabel": "Day 2",
		"groupPos":   2,
		"html":       `<img src="assets/cereal/bowl-001.png">`,
		"assetBase":  "/api/assets/2026/final/",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d body=%s", rec.Code, rec.Body.String())
	}

	got, err := s.GetLesson("final-copy")
	if err != nil {
		t.Fatal(err)
	}
	if got.AssetBase != "/api/assets/2026/final/" {
		t.Fatalf("assetBase not carried over: %q", got.AssetBase)
	}
}

// A from-scratch lesson (no assetBase) is still fine — its first upload assigns
// one. Just confirm create succeeds with an empty base.
func TestCreateLessonBlankAssetBase(t *testing.T) {
	h, s := newTestHandler(t)
	r := h.Routes()

	rec := doJSON(t, r, "POST", "/lessons", map[string]any{
		"slug": "blank-one", "title": "Blank", "groupLabel": "Day 1", "groupPos": 1,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	got, err := s.GetLesson("blank-one")
	if err != nil {
		t.Fatal(err)
	}
	if got.AssetBase != "" {
		t.Fatalf("expected empty assetBase, got %q", got.AssetBase)
	}
}
