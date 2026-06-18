package seed

import (
	"strings"
	"testing"

	"codecamp-ide/api/internal/store"
)

func TestRunPreservesExistingLessons(t *testing.T) {
	s := store.NewMemoryStore()
	if err := Run(s); err != nil {
		t.Fatal(err)
	}
	// Simulate an instructor edit to a starter.
	edited, _ := s.GetLesson("starter-site-1")
	edited.HTML = "<h1>INSTRUCTOR CUSTOMIZED</h1>"
	if err := s.UpsertLesson(edited); err != nil {
		t.Fatal(err)
	}

	// A second Run (deploy hook) must NOT clobber the edit.
	if err := Run(s); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetLesson("starter-site-1")
	if got.HTML != "<h1>INSTRUCTOR CUSTOMIZED</h1>" {
		t.Fatalf("instructor edit was overwritten: %q", got.HTML)
	}

	// ForceReseed restores the original source.
	if err := ForceReseed(s); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetLesson("starter-site-1")
	if got.HTML == "<h1>INSTRUCTOR CUSTOMIZED</h1>" {
		t.Fatal("force reseed did not restore source")
	}
}

func TestRunSeedsLessonsAndAssets(t *testing.T) {
	s := store.NewMemoryStore()
	if err := Run(s); err != nil {
		t.Fatal(err)
	}

	lessons, err := s.ListLessons()
	if err != nil {
		t.Fatal(err)
	}
	if len(lessons) == 0 {
		t.Fatal("no lessons seeded")
	}

	// The fix-it lesson must carry the deliberate bug (a manifest-driven
	// find/replace); the finished one must not. Proves transforms ran at seed time.
	broken, err := s.GetLesson("click-counter-broken")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(broken.JS, "BUG:") {
		t.Fatal("click-counter-broken missing injected bug")
	}
	finished, err := s.GetLesson("click-counter")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(finished.JS, "BUG:") {
		t.Fatal("click-counter (finished) should not carry the bug")
	}
	if broken.HTML == "" {
		t.Fatal("click-counter-broken has no html")
	}
	// Starters must link the canonical editor files so the preview (which only
	// applies CSS/JS when linked) renders them.
	if !strings.Contains(broken.HTML, `href="styles.css"`) {
		t.Fatal("click-counter-broken missing styles.css link")
	}
	if !strings.Contains(broken.HTML, `src="script.js"`) {
		t.Fatalf("click-counter-broken missing script.js link")
	}

	// Step truncation: the first step keeps less HTML than the complete one.
	step1, err := s.GetLesson("starter-site-1")
	if err != nil {
		t.Fatal(err)
	}
	full, err := s.GetLesson("starter-site-4")
	if err != nil {
		t.Fatal(err)
	}
	if len(step1.HTML) >= len(full.HTML) {
		t.Fatalf("step 1 (%d bytes) should be shorter than complete (%d bytes)", len(step1.HTML), len(full.HTML))
	}

	// Assets stored as bytes, listable by the lesson's asset prefix.
	if full.AssetBase != "/api/assets/sample/site/" {
		t.Fatalf("unexpected asset base %q", full.AssetBase)
	}
	assets, err := s.ListAssets("sample", "site/")
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) == 0 {
		t.Fatal("no assets under site/")
	}
	got, err := s.GetAsset("sample", assets[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Bytes) == 0 {
		t.Fatalf("asset %s has no bytes", assets[0].Path)
	}
	if got.ContentType == "" {
		t.Fatalf("asset %s has no content type", assets[0].Path)
	}
}
