// Package oidc adds optional single sign-on alongside the built-in
// email+password flow. It runs the Authorization Code flow, verifies the
// id_token, then issues the same DB-backed session the password flow uses.
// Instructor role is granted when the SSO email is in ADMIN_EMAILS. The
// sign-in button label comes from OIDC_PROVIDER_NAME (default "SSO").
package oidc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"encoding/json"
	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-chi/chi/v5"
	"golang.org/x/oauth2"

	"codecamp-ide/api/internal/store"
)

const stateCookie = "cc_oidc_state"

// Config is the OIDC env config. ClientID == "" means OIDC is disabled.
type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	// ProviderName labels the sign-in button ("Sign in with <name>"). Defaults
	// to "SSO" so the UI carries no hardcoded identity-provider branding.
	ProviderName string
	// AllowedHosts lets SSO work on more than one domain (e.g. internal +
	// public). When the request's Host matches one of these, the redirect_uri is
	// built as https://<host><callback-path> per request instead of the single
	// RedirectURI. RedirectURI stays the fallback for any other/unknown host.
	AllowedHosts  []string
	DiscoveryURL  string
	AuthURL       string
	TokenURL      string
	UserInfoURL   string
	JWKSURL       string
	EndSessionURL string
	Scopes        []string
	// AllowUnverifiedEmail trusts the email claim even when the provider doesn't
	// assert email_verified. Off by default (secure); enable ONLY for a trusted
	// first-party IdP that verifies emails but omits the claim, since instructor
	// role is keyed on the email.
	AllowUnverifiedEmail bool
}

// Load reads OIDC settings via getenv (os.Getenv in prod). Returns nil when
// OIDC_CLIENT_ID is unset, so callers can treat OIDC as off.
func Load(getenv func(string) string) *Config {
	if getenv("OIDC_CLIENT_ID") == "" {
		return nil
	}
	scopes := strings.Fields(getenv("OIDC_SCOPES"))
	if len(scopes) == 0 {
		scopes = []string{gooidc.ScopeOpenID, "profile", "email"}
	}
	providerName := getenv("OIDC_PROVIDER_NAME")
	if providerName == "" {
		providerName = "SSO"
	}
	return &Config{
		ClientID:             getenv("OIDC_CLIENT_ID"),
		ClientSecret:         getenv("OIDC_CLIENT_SECRET"),
		RedirectURI:          getenv("OIDC_REDIRECT_URI"),
		ProviderName:         providerName,
		AllowedHosts:         splitHosts(getenv("OIDC_ALLOWED_HOSTS")),
		DiscoveryURL:         getenv("OIDC_DISCOVERY_URL"),
		AuthURL:              getenv("OIDC_AUTHORIZE_URL"),
		TokenURL:             getenv("OIDC_TOKEN_URL"),
		UserInfoURL:          getenv("OIDC_USERINFO_URL"),
		JWKSURL:              getenv("OIDC_JWKS_URL"),
		EndSessionURL:        getenv("OIDC_END_SESSION_URL"),
		Scopes:               scopes,
		AllowUnverifiedEmail: getenv("OIDC_ALLOW_UNVERIFIED_EMAIL") == "true",
	}
}

// splitHosts parses the comma-separated OIDC_ALLOWED_HOSTS into trimmed,
// non-empty hostnames.
func splitHosts(s string) []string {
	out := []string{}
	for _, h := range strings.Split(s, ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// emailAcceptable decides whether to trust the token's email: a verified email
// always passes; an unverified one passes only when explicitly allowed.
func emailAcceptable(verified, allowUnverified bool) bool {
	return verified || allowUnverified
}

// issuerURL derives the OIDC issuer (scheme://host) from the discovery URL, or
// failing that the authorize/token URL, so id_token `iss` validation works
// whether or not discovery is used.
func (c *Config) issuerURL() string {
	for _, u := range []string{c.DiscoveryURL, c.AuthURL, c.TokenURL} {
		if u == "" {
			continue
		}
		if strings.Contains(u, "/.well-known/openid-configuration") {
			return strings.TrimSuffix(strings.TrimSuffix(u, "/.well-known/openid-configuration"), "/")
		}
		if parsed, err := url.Parse(u); err == nil && parsed.Host != "" {
			return parsed.Scheme + "://" + parsed.Host
		}
	}
	return ""
}

type Handler struct {
	cfg             *Config
	store           store.Store
	admins          map[string]bool
	ttl             time.Duration
	oauth           *oauth2.Config
	verifier        *gooidc.IDTokenVerifier
	secure          bool   // set Secure on the state cookie (https redirect)
	callbackPath    string // path of RedirectURI, reused to build per-host URIs
	allowUnverified bool
}

// New builds the handler, fetching provider metadata via discovery when
// OIDC_DISCOVERY_URL is set, otherwise from the explicit endpoint env vars.
func New(ctx context.Context, cfg *Config, s store.Store, adminEmails []string, ttl time.Duration) (*Handler, error) {
	issuer := cfg.issuerURL()
	var provider *gooidc.Provider
	var err error
	if cfg.DiscoveryURL != "" {
		provider, err = gooidc.NewProvider(ctx, issuer)
		if err != nil {
			return nil, fmt.Errorf("oidc discovery: %w", err)
		}
	} else {
		provider = (&gooidc.ProviderConfig{
			IssuerURL:   issuer,
			AuthURL:     cfg.AuthURL,
			TokenURL:    cfg.TokenURL,
			UserInfoURL: cfg.UserInfoURL,
			JWKSURL:     cfg.JWKSURL,
		}).NewProvider(ctx)
	}

	admins := make(map[string]bool, len(adminEmails))
	for _, e := range adminEmails {
		admins[strings.ToLower(strings.TrimSpace(e))] = true
	}

	return &Handler{
		cfg:    cfg,
		store:  s,
		admins: admins,
		ttl:    ttl,
		oauth: &oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURI,
			Endpoint:     provider.Endpoint(),
			Scopes:       cfg.Scopes,
		},
		verifier:        provider.Verifier(&gooidc.Config{ClientID: cfg.ClientID}),
		secure:          strings.HasPrefix(cfg.RedirectURI, "https://"),
		callbackPath:    callbackPath(cfg.RedirectURI),
		allowUnverified: cfg.AllowUnverifiedEmail,
	}, nil
}

// callbackPath extracts the path from the configured RedirectURI (e.g.
// "/auth/callback") so per-host redirect URIs reuse the exact registered path.
func callbackPath(redirectURI string) string {
	if u, err := url.Parse(redirectURI); err == nil && u.Path != "" {
		return u.Path
	}
	return "/auth/callback"
}

// redirectURIFor returns the redirect_uri to use for this request. When the
// request Host is in AllowedHosts, it's built per-host so SSO works natively on
// each domain; otherwise it falls back to the single configured RedirectURI.
// Only allowlisted hosts are honored — never reflect an arbitrary Host into the
// OAuth flow (open-redirect / code-leak hygiene).
func (h *Handler) redirectURIFor(r *http.Request) string {
	for _, a := range h.cfg.AllowedHosts {
		if strings.EqualFold(r.Host, a) {
			return "https://" + a + h.callbackPath
		}
	}
	return h.cfg.RedirectURI
}

func (h *Handler) EndSessionURL() string { return h.cfg.EndSessionURL }

// Routes mounts the browser-facing login start and a config probe. (The
// callback is registered separately at the exact OIDC_REDIRECT_URI path.) When
// OIDC is disabled these routes aren't mounted at all, so the client's /config
// fetch 404s and it hides the SSO button.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/login", h.Login)
	r.Get("/config", h.config)
	return r
}

func (h *Handler) config(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"enabled":       true,
		"endSessionUrl": h.cfg.EndSessionURL,
		"providerName":  h.cfg.ProviderName,
	})
}

// Login starts the flow: stash state+nonce in a short-lived cookie, redirect to
// the provider's authorize endpoint.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	state, nonce := randToken(), randToken()
	// Pick the redirect_uri for this domain and stash it in the cookie so the
	// callback's token Exchange uses the exact same value (OAuth requires the two
	// redirect_uri values to match).
	redirectURI := h.redirectURIFor(r)
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookie,
		Value:    state + "|" + nonce + "|" + redirectURI,
		Path:     "/",
		MaxAge:   300,
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, h.oauth.AuthCodeURL(state, gooidc.Nonce(nonce),
		oauth2.SetAuthURLParam("redirect_uri", redirectURI)), http.StatusFound)
}

// Callback handles the provider redirect (the registered OIDC_REDIRECT_URI),
// verifies the id_token, issues a session, and bounces back to the SPA with the
// token in the URL fragment (kept out of server logs / Referer).
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(stateCookie)
	if err != nil {
		h.fail(w, r, "missing state")
		return
	}
	clearCookie(w, h.secure)
	parts := strings.SplitN(c.Value, "|", 3)
	if len(parts) != 3 || r.URL.Query().Get("state") != parts[0] {
		h.fail(w, r, "bad state")
		return
	}
	wantNonce, redirectURI := parts[1], parts[2]

	ctx := r.Context()
	// redirect_uri must match the one sent at /login (stashed in the cookie).
	tok, err := h.oauth.Exchange(ctx, r.URL.Query().Get("code"),
		oauth2.SetAuthURLParam("redirect_uri", redirectURI))
	if err != nil {
		h.fail(w, r, "token exchange failed")
		return
	}
	rawID, ok := tok.Extra("id_token").(string)
	if !ok {
		h.fail(w, r, "no id_token")
		return
	}
	idToken, err := h.verifier.Verify(ctx, rawID)
	if err != nil {
		h.fail(w, r, "id_token verify failed")
		return
	}
	if idToken.Nonce != wantNonce {
		h.fail(w, r, "nonce mismatch")
		return
	}

	var claims struct {
		Email             string `json:"email"`
		EmailVerified     bool   `json:"email_verified"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil {
		h.fail(w, r, "claims parse failed")
		return
	}
	// Reject unverified emails: instructor role is keyed on ADMIN_EMAILS, so an
	// account with an attacker-set, unverified email must never be trusted to
	// match an admin address (or link to an existing local account).
	if !emailAcceptable(claims.EmailVerified, h.allowUnverified) {
		log.Printf("oidc: rejecting unverified email %q", claims.Email)
		h.fail(w, r, "email not verified")
		return
	}

	// When signups are paused, only people who already have an account may sign
	// in — a first-time SSO user gets a 404, same as a stranger trying to
	// register. IssueSession would otherwise auto-provision them.
	if h.signupPaused() {
		if _, err := h.store.GetUserByEmail(claims.Email); errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
	}

	token, err := IssueSession(h.store, h.admins, h.ttl, claims.Email, displayName(claims.Name, claims.PreferredUsername, claims.Email))
	if err != nil {
		log.Printf("oidc: issue session: %v", err)
		h.fail(w, r, "could not sign you in")
		return
	}
	// Fragment, not query: the token never reaches the server or access logs.
	http.Redirect(w, r, "/#token="+url.QueryEscape(token), http.StatusFound)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, reason string) {
	http.Redirect(w, r, "/#oidc_error="+url.QueryEscape(reason), http.StatusFound)
}

// signupPaused mirrors the auth package: when the instructor toggle is on, no
// new account may be provisioned (here, via first-time SSO).
func (h *Handler) signupPaused() bool {
	v, _ := h.store.GetSetting(store.SettingSignupPaused)
	return v == "true"
}

// IssueSession gets-or-creates the user for email, grants instructor when the
// email is an admin, and returns a fresh session token.
func IssueSession(s store.Store, admins map[string]bool, ttl time.Duration, email, name string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", errors.New("no email in token")
	}
	u, err := s.UpsertUser(email, name)
	if err != nil {
		return "", err
	}
	if admins[email] && u.Role != store.RoleInstructor {
		if err := s.PromoteToInstructor(email); err != nil {
			return "", err
		}
	}
	return s.CreateSession(u.ID, ttl)
}

func displayName(name, preferred, email string) string {
	for _, c := range []string{name, preferred} {
		if strings.TrimSpace(c) != "" {
			return c
		}
	}
	if at := strings.IndexByte(email, '@'); at > 0 {
		return email[:at]
	}
	return email
}

func clearCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: stateCookie, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
}

func randToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
