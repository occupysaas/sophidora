package auth

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"golang.org/x/oauth2"
)

const (
	oidcPath      = Path + "/oidc"
	callbackPath  = oidcPath + "/callback"
	attemptCookie = "sophidora_oidc"
	attemptLife   = 10 * time.Minute
)

// OIDCConfig is the OpenID Connect provider, from the environment.
type OIDCConfig struct {
	Issuer, ClientID, ClientSecret, Name string
	// SignOut goes on to the provider after signing out here.
	SignOut bool
}

// OIDCRoutes adds single sign-on, without contacting the provider. Without an
// issuer it only adds the operation that says so.
func (s *Service) OIDCRoutes(mux *http.ServeMux, origin string, c OIDCConfig) error {
	if c != (OIDCConfig{}) {
		switch {
		case c.Issuer == "" || strings.TrimSpace(c.ClientID) == "":
			return errors.New("set both SOPHIDORA_OIDC_ISSUER and SOPHIDORA_OIDC_CLIENT_ID for OpenID Connect")
		case origin == "":
			return errors.New("set SOPHIDORA_URL for OpenID Connect")
		case !secureEndpoint(c.Issuer) || strings.Contains(c.Issuer, "?"):
			return errors.New("SOPHIDORA_OIDC_ISSUER must be an HTTPS issuer URL without query or fragment (HTTP allowed on loopback)")
		}
		s.provider = &provider{OIDCConfig: c, origin: origin, redirect: origin + callbackPath}
		mux.HandleFunc("GET "+oidcPath+"/start", httpapi.Handle(s.startOIDC))
		mux.HandleFunc("GET "+callbackPath, httpapi.Handle(s.callback))
		mux.HandleFunc("GET "+signedOutPath, httpapi.Handle(s.provider.signedOut))
	}
	mux.HandleFunc("GET "+Path+"/sign-in", httpapi.Handle(func(w http.ResponseWriter, _ *http.Request) error {
		httpapi.JSON(w, http.StatusOK, map[string]any{"singleSignOn": s.provider != nil, "name": strings.TrimSpace(c.Name)})
		return nil
	}))
	return nil
}

func oidcFailure(w http.ResponseWriter, r *http.Request, code, reason string) error {
	slog.Warn("OpenID sign-in failed", "reason", reason)
	http.Redirect(w, r, "/sign-in?error=oidc-"+code, http.StatusFound)
	return nil
}

func (p *provider) setAttempt(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: attemptCookie, Value: value, Path: callbackPath, MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(p.redirect, "https://"),
	})
}

func localReturn(path string) bool {
	// Leave room for state, nonce, verifier and base64 expansion in a 4 KiB cookie.
	if len(path) > 2500 || !strings.HasPrefix(path, "/") {
		return false
	}
	decoded, err := url.PathUnescape(path)
	return err == nil && !strings.HasPrefix(decoded, "//") && !strings.Contains(decoded, "\\") && strings.IndexFunc(decoded, unicode.IsControl) < 0
}

func (s *Service) startOIDC(w http.ResponseWriter, r *http.Request) error {
	p := s.provider
	w.Header().Set("Cache-Control", "no-store")
	q, err := url.ParseQuery(r.URL.RawQuery)
	dest := q.Get("return")
	if !q.Has("return") {
		dest = "/"
	}
	if err != nil || len(q["return"]) > 1 || !localReturn(dest) {
		return oidcFailure(w, r, "refused", "invalid return path")
	}
	about, err := p.discover(oidc.ClientContext(r.Context(), providerHTTP))
	if err != nil {
		return oidcFailure(w, r, "unavailable", "discovery")
	}
	state, nonce, verifier := newSecret(), newSecret(), oauth2.GenerateVerifier()
	cookie := strings.Join([]string{state, nonce, verifier, base64.RawURLEncoding.EncodeToString([]byte(dest))}, ".")
	batch := &pgx.Batch{}
	batch.Queue("DELETE FROM oidc_attempts WHERE expires_at <= now()")
	batch.Queue("INSERT INTO oidc_attempts (cookie_hash, expires_at) VALUES ($1, $2)", hashSecret(cookie), time.Now().Add(attemptLife))
	if err := s.DB.SendBatch(r.Context(), batch).Close(); err != nil {
		return oidcFailure(w, r, "unavailable", "saving attempt")
	}
	p.setAttempt(w, cookie, int(attemptLife.Seconds()))
	http.Redirect(w, r, about.client.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusFound)
	return nil
}

// callback finishes an attempt. Each attempt works once, in the browser that
// started it.
func (s *Service) callback(w http.ResponseWriter, r *http.Request) error {
	p := s.provider
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	p.setAttempt(w, "", -1)
	cookie, err := r.Cookie(attemptCookie)
	if err != nil {
		return oidcFailure(w, r, "expired", "missing cookie")
	}
	done, err := s.DB.Exec(r.Context(), "DELETE FROM oidc_attempts WHERE cookie_hash = $1 AND expires_at > now()", hashSecret(cookie.Value))
	if err != nil {
		return oidcFailure(w, r, "unavailable", "reading attempt")
	}
	parts := strings.Split(cookie.Value, ".")
	if done.RowsAffected() == 0 || len(parts) != 4 {
		return oidcFailure(w, r, "expired", "unknown or expired attempt")
	}
	state, nonce, verifier := parts[0], parts[1], parts[2]
	dest, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || !localReturn(string(dest)) {
		return oidcFailure(w, r, "refused", "invalid return path")
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(state), []byte(q.Get("state"))) != 1 {
		return oidcFailure(w, r, "refused", "state")
	}
	if q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != p.Issuer) {
		return oidcFailure(w, r, "refused", "response issuer")
	}
	if q.Has("error") || len(q["code"]) != 1 || q.Get("code") == "" {
		return oidcFailure(w, r, "refused", "authorization")
	}
	ctx := oidc.ClientContext(r.Context(), providerHTTP)
	about, err := p.discover(ctx)
	if err != nil {
		return oidcFailure(w, r, "unavailable", "discovery")
	}
	if about.sendsIssuer && !q.Has("iss") {
		return oidcFailure(w, r, "refused", "missing response issuer")
	}
	tokens, err := about.client.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		return oidcFailure(w, r, "refused", "code exchange")
	}
	raw, _ := tokens.Extra("id_token").(string)
	person, err := about.verify(ctx, raw, p.Issuer, nonce)
	if err != nil {
		return oidcFailure(w, r, "refused", "ID token")
	}
	err = s.startSession(w, r, person.issuer, func(tx pgx.Tx) (string, error) { return linkedAccount(r, tx, person) })
	switch {
	case err == nil:
		http.Redirect(w, r, string(dest), http.StatusFound)
		return nil
	case errors.Is(err, errInactive), errors.Is(err, errNoAccount), errors.Is(err, errUnverified):
		return oidcFailure(w, r, err.Error(), err.Error())
	default:
		slog.Error("OpenID sign-in", "error", err)
		return oidcFailure(w, r, "unavailable", "saving session")
	}
}

var (
	errInactive   = errors.New("inactive")
	errNoAccount  = errors.New("no-account")
	errUnverified = errors.New("unverified")
)

// linkedAccount finds the account of someone who is signing in, by their link
// or, the first time, by their verified address. Whoever runs the server chose
// the provider, and so trusts it with the addresses of all accounts.
func linkedAccount(r *http.Request, tx pgx.Tx, person *identity) (string, error) {
	ctx := r.Context()
	var id string
	var active bool
	err := tx.QueryRow(ctx, `SELECT id::text, active FROM users JOIN oidc_links ON user_id = id
		WHERE issuer = $1 AND subject = $2 FOR NO KEY UPDATE OF users`, person.issuer, person.subject).Scan(&id, &active)
	if err == nil && !active {
		return "", errInactive
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return id, err
	}
	if !person.verified {
		return "", errUnverified
	}
	err = tx.QueryRow(ctx, "SELECT id::text, active FROM users WHERE email = lower($1) FOR NO KEY UPDATE", person.email).Scan(&id, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNoAccount
	}
	if err != nil {
		return "", err
	}
	if !active {
		return "", errInactive
	}
	// The account may have a link already: to someone else, or to this person
	// if they finished in another tab just before.
	if _, err = tx.Exec(ctx, "INSERT INTO oidc_links (issuer, subject, user_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING", person.issuer, person.subject, id); err != nil {
		return "", err
	}
	var mine bool
	err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM oidc_links WHERE issuer = $1 AND subject = $2 AND user_id = $3)", person.issuer, person.subject, id).Scan(&mine)
	if err == nil && !mine {
		return "", errNoAccount
	}
	return id, err
}
