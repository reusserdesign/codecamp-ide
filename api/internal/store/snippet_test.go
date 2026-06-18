package store

import (
	"errors"
	"testing"
)

func TestSnippetCRUD(t *testing.T) {
	s := NewMemoryStore()

	if got, _ := s.ListSnippets("intro"); len(got) != 0 {
		t.Fatalf("expected none, got %d", len(got))
	}

	a, err := s.UpsertSnippet(Snippet{
		LessonSlug: "intro", Folder: "buttons", Name: "primary.html",
		Language: "html", Content: "<button>Go</button>",
	})
	if err != nil || a.ID == "" {
		t.Fatalf("upsert: %v id=%q", err, a.ID)
	}
	if _, err := s.UpsertSnippet(Snippet{
		LessonSlug: "intro", Folder: "", Name: "reset.css",
		Language: "css", Content: "*{margin:0}",
	}); err != nil {
		t.Fatal(err)
	}

	got, err := s.ListSnippets("intro")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2, got %d", len(got))
	}
	// Ordered by (folder, name): "" folder sorts before "buttons".
	if got[0].Name != "reset.css" || got[1].Name != "primary.html" {
		t.Fatalf("bad order: %s, %s", got[0].Name, got[1].Name)
	}

	// Re-upsert same (lesson, folder, name) updates in place, not duplicates.
	upd, err := s.UpsertSnippet(Snippet{
		LessonSlug: "intro", Folder: "buttons", Name: "primary.html",
		Language: "html", Content: "<button>Updated</button>",
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.ID != a.ID {
		t.Fatalf("re-upsert made a new row: %q vs %q", upd.ID, a.ID)
	}
	if got, _ := s.ListSnippets("intro"); len(got) != 2 {
		t.Fatalf("re-upsert duplicated, now %d", len(got))
	}

	if err := s.DeleteSnippet(a.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ListSnippets("intro"); len(got) != 1 {
		t.Fatalf("after delete want 1, got %d", len(got))
	}
	if err := s.DeleteSnippet("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete missing: want ErrNotFound, got %v", err)
	}
}

func TestSnippetScopedByLesson(t *testing.T) {
	s := NewMemoryStore()
	if _, err := s.UpsertSnippet(Snippet{LessonSlug: "a", Name: "x.html", Language: "html", Content: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpsertSnippet(Snippet{LessonSlug: "b", Name: "y.html", Language: "html", Content: "y"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ListSnippets("a"); len(got) != 1 || got[0].Name != "x.html" {
		t.Fatalf("lesson scoping leaked: %+v", got)
	}
}
