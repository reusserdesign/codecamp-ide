package auth

import (
	"net/http"
	"testing"

	"codecamp-ide/api/internal/store"
)

func TestRegisterBlockedWhenSignupPaused(t *testing.T) {
	h, s := newTestHandler()
	if err := s.SetSetting(store.SettingSignupPaused, "true"); err != nil {
		t.Fatal(err)
	}
	r := h.Routes()

	rec := doJSON(t, r, "POST", "/register", map[string]string{
		"email": "stranger@example.com", "username": "x", "password": "moon42",
	}, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("paused register status = %d (want 404)", rec.Code)
	}
	// No account should have been created.
	if _, err := s.GetUserByEmail("stranger@example.com"); err == nil {
		t.Fatal("account was created despite paused signups")
	}
}

func TestExistingLoginUnaffectedByPause(t *testing.T) {
	h, s := newTestHandler()
	r := h.Routes()

	// Register before pausing.
	doJSON(t, r, "POST", "/register", map[string]string{
		"email": "camper@example.com", "username": "c", "password": "moon42",
	}, "")
	if err := s.SetSetting(store.SettingSignupPaused, "true"); err != nil {
		t.Fatal(err)
	}

	// Existing camper still logs in while signups are paused.
	rec := doJSON(t, r, "POST", "/login", map[string]string{
		"email": "camper@example.com", "password": "moon42",
	}, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("existing login under pause = %d (want 200)", rec.Code)
	}
}
