package oidc

import (
	"net/http/httptest"
	"testing"
	"time"

	"codecamp-ide/api/internal/store"
)

func TestSplitHosts(t *testing.T) {
	got := splitHosts(" a.example.com ,, b.example.com,")
	if len(got) != 2 || got[0] != "a.example.com" || got[1] != "b.example.com" {
		t.Fatalf("splitHosts = %v", got)
	}
	if len(splitHosts("")) != 0 {
		t.Fatal("empty should yield no hosts")
	}
}

func TestCallbackPath(t *testing.T) {
	if p := callbackPath("https://codecamp.example.com/auth/callback"); p != "/auth/callback" {
		t.Fatalf("path = %q", p)
	}
	if p := callbackPath(""); p != "/auth/callback" {
		t.Fatalf("fallback path = %q", p)
	}
}

func TestRedirectURIFor(t *testing.T) {
	h := &Handler{
		cfg: &Config{
			RedirectURI:  "https://codecamp.example.com/auth/callback",
			AllowedHosts: []string{"codecamp.example.com", "camp.example.com"},
		},
		callbackPath: "/auth/callback",
	}
	cases := map[string]string{
		// allowlisted hosts get a per-host redirect_uri
		"camp.example.com":     "https://camp.example.com/auth/callback",
		"codecamp.example.com": "https://codecamp.example.com/auth/callback",
		// unknown host falls back to the configured RedirectURI (no Host reflection)
		"evil.example.com": "https://codecamp.example.com/auth/callback",
	}
	for host, want := range cases {
		r := httptest.NewRequest("GET", "https://"+host+"/api/oidc/login", nil)
		r.Host = host
		if got := h.redirectURIFor(r); got != want {
			t.Fatalf("host %s: redirectURIFor = %q, want %q", host, got, want)
		}
	}
}

func TestLoadDisabledWithoutClientID(t *testing.T) {
	if Load(func(string) string { return "" }) != nil {
		t.Fatal("expected nil config when OIDC_CLIENT_ID unset")
	}
}

func TestLoadDefaultsScopes(t *testing.T) {
	env := map[string]string{"OIDC_CLIENT_ID": "123"}
	c := Load(func(k string) string { return env[k] })
	if c == nil {
		t.Fatal("expected config")
	}
	if len(c.Scopes) != 3 || c.Scopes[0] != "openid" {
		t.Fatalf("default scopes = %v", c.Scopes)
	}
}

func TestIssuerURLFromDiscovery(t *testing.T) {
	c := &Config{DiscoveryURL: "https://id.example.com/.well-known/openid-configuration"}
	if got := c.issuerURL(); got != "https://id.example.com" {
		t.Fatalf("issuer = %q", got)
	}
}

func TestIssuerURLFromEndpoint(t *testing.T) {
	c := &Config{AuthURL: "https://id.example.com/oauth/authorize"}
	if got := c.issuerURL(); got != "https://id.example.com" {
		t.Fatalf("issuer = %q", got)
	}
}

func TestIssueSessionCreatesStudent(t *testing.T) {
	s := store.NewMemoryStore()
	admins := map[string]bool{}
	tok, err := IssueSession(s, admins, time.Hour, "Kid@Example.com", "kid")
	if err != nil {
		t.Fatal(err)
	}
	if tok == "" {
		t.Fatal("no token")
	}
	u, err := s.GetSessionUser(tok)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "kid@example.com" {
		t.Fatalf("email = %q", u.Email)
	}
	if u.Role != store.RoleStudent {
		t.Fatalf("role = %q, want student", u.Role)
	}
}

func TestIssueSessionGrantsInstructorForAdmin(t *testing.T) {
	s := store.NewMemoryStore()
	admins := map[string]bool{"boss@example.com": true}
	tok, err := IssueSession(s, admins, time.Hour, "boss@example.com", "Boss")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := s.GetSessionUser(tok)
	if u.Role != store.RoleInstructor {
		t.Fatalf("role = %q, want instructor", u.Role)
	}
}

func TestEmailAcceptable(t *testing.T) {
	cases := []struct {
		verified, allow, want bool
	}{
		{true, false, true},   // verified always ok
		{true, true, true},    //
		{false, false, false}, // unverified rejected by default
		{false, true, true},   // unverified allowed only with opt-in
	}
	for _, c := range cases {
		if got := emailAcceptable(c.verified, c.allow); got != c.want {
			t.Errorf("emailAcceptable(%v,%v) = %v, want %v", c.verified, c.allow, got, c.want)
		}
	}
}

func TestLoadAllowUnverifiedEmail(t *testing.T) {
	env := map[string]string{"OIDC_CLIENT_ID": "x", "OIDC_ALLOW_UNVERIFIED_EMAIL": "true"}
	c := Load(func(k string) string { return env[k] })
	if !c.AllowUnverifiedEmail {
		t.Fatal("expected AllowUnverifiedEmail true")
	}
}

func TestIssueSessionRequiresEmail(t *testing.T) {
	if _, err := IssueSession(store.NewMemoryStore(), nil, time.Hour, "", "x"); err == nil {
		t.Fatal("expected error for empty email")
	}
}
