package store

import (
	"errors"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	s := NewMemoryStore()

	if _, err := s.GetSetting(SettingSignupPaused); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unset key: want ErrNotFound, got %v", err)
	}
	if err := s.SetSetting(SettingSignupPaused, "true"); err != nil {
		t.Fatal(err)
	}
	v, err := s.GetSetting(SettingSignupPaused)
	if err != nil || v != "true" {
		t.Fatalf("got %q, %v", v, err)
	}
	// Overwrite.
	if err := s.SetSetting(SettingSignupPaused, "false"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.GetSetting(SettingSignupPaused); v != "false" {
		t.Fatalf("overwrite: got %q", v)
	}
}

func TestFeaturePens(t *testing.T) {
	s := NewMemoryStore()
	u, err := s.CreateUser("kid@camp.test", "kid", "", RoleStudent)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.UpsertUserLessonPen(u.ID, "intro", Pen{Title: "Mine", HTML: "<h1>hi</h1>"})
	if err != nil {
		t.Fatal(err)
	}

	if got, _ := s.ListFeaturedPens(); len(got) != 0 {
		t.Fatalf("nothing featured yet, got %d", len(got))
	}
	if err := s.SetPenFeatured(p.ID, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListFeaturedPens()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != p.ID {
		t.Fatalf("want 1 featured (%s), got %+v", p.ID, got)
	}

	// Featured is sticky across a camper re-save (UpsertUserLessonPen).
	if _, err := s.UpsertUserLessonPen(u.ID, "intro", Pen{Title: "Edited", HTML: "<h1>v2</h1>"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ListFeaturedPens(); len(got) != 1 {
		t.Fatalf("featured should survive a re-save, got %d", len(got))
	}

	if err := s.SetPenFeatured(p.ID, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ListFeaturedPens(); len(got) != 0 {
		t.Fatalf("unfeatured, got %d", len(got))
	}
}

func TestSetPenFeaturedMissing(t *testing.T) {
	s := NewMemoryStore()
	if err := s.SetPenFeatured("nope", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
