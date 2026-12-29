package gidora

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/auth"
	"golang.org/x/oauth2"
)

type endpoints struct {
	authURL     string
	tokenURL    string
	revokeURL   string
	sendsIssuer bool
}

var errGrantRevoked = errors.New("gidora grant is no longer valid")

func (s *Service) discover(ctx context.Context) (*endpoints, error) {
	// Nobody waits for the mutex while Gidora answers. Asking twice does no harm.
	s.mu.Lock()
	known := s.found
	s.mu.Unlock()
	if known != nil {
		return known, nil
	}
	ctx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.URL+"/.well-known/oauth-authorization-server", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gidora discovery returned %d", resp.StatusCode)
	}
	body, err := readLimited(resp.Body)
	if err != nil {
		return nil, err
	}
	var meta struct {
		Issuer      string `json:"issuer"`
		AuthURL     string `json:"authorization_endpoint"`
		TokenURL    string `json:"token_endpoint"`
		RevokeURL   string `json:"revocation_endpoint"`
		SendsIssuer bool   `json:"authorization_response_iss_parameter_supported"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, err
	}
	if strings.TrimSuffix(meta.Issuer, "/") != s.cfg.URL {
		return nil, errors.New("gidora discovery issuer mismatch")
	}
	if !sameOrigin(meta.AuthURL, s.cfg.URL) || !sameOrigin(meta.TokenURL, s.cfg.URL) {
		return nil, errors.New("gidora discovery endpoints do not match configured origin")
	}
	if meta.RevokeURL != "" && !sameOrigin(meta.RevokeURL, s.cfg.URL) {
		return nil, errors.New("gidora revocation endpoint does not match configured origin")
	}
	found := &endpoints{
		authURL:     meta.AuthURL,
		tokenURL:    meta.TokenURL,
		revokeURL:   meta.RevokeURL,
		sendsIssuer: meta.SendsIssuer,
	}
	s.mu.Lock()
	s.found = found
	s.mu.Unlock()
	return found, nil
}

func (s *Service) setAttemptCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     attemptCookie,
		Value:    value,
		Path:     callbackPath,
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(s.Origin, "https://"),
	})
}

func (s *Service) connect(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !s.on {
		return errDisabled
	}
	w.Header().Set("Cache-Control", "no-store")
	q, err := url.ParseQuery(r.URL.RawQuery)
	dest := q.Get("returnTo")
	if !q.Has("returnTo") || dest == "" {
		dest = "/"
	}
	if err != nil || len(q["returnTo"]) > 1 || !localReturn(dest) {
		http.Redirect(w, r, "/?gidora=error", http.StatusFound)
		return nil
	}
	about, err := s.discover(r.Context())
	if err != nil {
		slog.Warn("gidora discovery failed", "error", err)
		http.Redirect(w, r, withQuery(dest, "gidora", "unavailable"), http.StatusFound)
		return nil
	}
	state := newSecret()
	nonce := newSecret()
	verifier := oauth2.GenerateVerifier()
	verifierEnc, err := seal(s.cfg.TokenKey, []byte(verifier))
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	batch.Queue("DELETE FROM gidora_oauth_states WHERE expires_at <= now()")
	batch.Queue(
		`INSERT INTO gidora_oauth_states (state_hash, user_id, verifier_enc, return_to, expires_at)
		 VALUES ($1, $2, $3, $4, $5)`,
		stateDigest(state, nonce), u.ID, verifierEnc, dest, time.Now().Add(attemptLife),
	)
	if err := s.DB.SendBatch(r.Context(), batch).Close(); err != nil {
		return err
	}
	s.setAttemptCookie(w, nonce, int(attemptLife.Seconds()))

	target, err := url.Parse(about.authURL)
	if err != nil {
		return err
	}
	params := target.Query()
	params.Set("client_id", s.cfg.ClientID)
	params.Set("response_type", "code")
	params.Set("redirect_uri", s.redirectURI())
	params.Set("scope", requiredScopes)
	params.Set("state", state)
	params.Set("code_challenge_method", "S256")
	params.Set("code_challenge", s256Challenge(verifier))
	target.RawQuery = params.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
	return nil
}

func (s *Service) callback(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !s.on {
		return errDisabled
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	s.setAttemptCookie(w, "", -1)

	cookie, err := r.Cookie(attemptCookie)
	if err != nil || cookie.Value == "" {
		http.Redirect(w, r, "/?gidora=expired", http.StatusFound)
		return nil
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || q.Get("state") == "" {
		http.Redirect(w, r, "/?gidora=error", http.StatusFound)
		return nil
	}
	var verifierEnc []byte
	var returnTo string
	err = s.DB.QueryRow(r.Context(),
		`DELETE FROM gidora_oauth_states
		 WHERE state_hash = $1 AND user_id = $2 AND expires_at > now()
		 RETURNING verifier_enc, return_to`,
		stateDigest(q.Get("state"), cookie.Value), u.ID,
	).Scan(&verifierEnc, &returnTo)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Redirect(w, r, "/?gidora=expired", http.StatusFound)
		return nil
	}
	if err != nil {
		return err
	}
	if !localReturn(returnTo) {
		returnTo = "/"
	}
	if q.Has("error") {
		code := "error"
		if q.Get("error") == "access_denied" {
			code = "denied"
		}
		http.Redirect(w, r, withQuery(returnTo, "gidora", code), http.StatusFound)
		return nil
	}
	if len(q["code"]) != 1 || q.Get("code") == "" {
		http.Redirect(w, r, withQuery(returnTo, "gidora", "error"), http.StatusFound)
		return nil
	}
	if q.Has("iss") && (len(q["iss"]) != 1 || strings.TrimSuffix(q.Get("iss"), "/") != s.cfg.URL) {
		http.Redirect(w, r, withQuery(returnTo, "gidora", "error"), http.StatusFound)
		return nil
	}
	about, err := s.discover(r.Context())
	if err != nil {
		slog.Warn("gidora discovery failed on callback", "error", err)
		http.Redirect(w, r, withQuery(returnTo, "gidora", "unavailable"), http.StatusFound)
		return nil
	}
	if about.sendsIssuer && !q.Has("iss") {
		http.Redirect(w, r, withQuery(returnTo, "gidora", "error"), http.StatusFound)
		return nil
	}
	verifier, err := open(s.cfg.TokenKey, verifierEnc)
	if err != nil {
		http.Redirect(w, r, withQuery(returnTo, "gidora", "error"), http.StatusFound)
		return nil
	}
	tok, err := s.exchangeToken(r.Context(), about.tokenURL, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {q.Get("code")},
		"redirect_uri":  {s.redirectURI()},
		"code_verifier": {string(verifier)},
	})
	if err != nil || tok.AccessToken == "" {
		slog.Warn("gidora token exchange failed", "error", err)
		http.Redirect(w, r, withQuery(returnTo, "gidora", "error"), http.StatusFound)
		return nil
	}
	accessEnc, err := seal(s.cfg.TokenKey, []byte(tok.AccessToken))
	if err != nil {
		return err
	}
	refreshEnc, err := seal(s.cfg.TokenKey, []byte(tok.RefreshToken))
	if err != nil {
		return err
	}
	expiresAt := tokenExpiry(tok.ExpiresIn)
	if _, err := s.DB.Exec(r.Context(),
		`INSERT INTO gidora_tokens (user_id, access_enc, refresh_enc, expires_at, updated_at)
		 VALUES ($1, $2, $3, $4, now())
		 ON CONFLICT (user_id) DO UPDATE
		 SET access_enc = EXCLUDED.access_enc,
		     refresh_enc = EXCLUDED.refresh_enc,
		     expires_at = EXCLUDED.expires_at,
		     renewing_until = NULL,
		     updated_at = now()`,
		u.ID, accessEnc, refreshEnc, expiresAt,
	); err != nil {
		return err
	}
	http.Redirect(w, r, returnTo, http.StatusFound)
	return nil
}

func (s *Service) disconnect(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !s.on {
		return errDisabled
	}
	var refreshEnc []byte
	err := s.DB.QueryRow(r.Context(),
		"DELETE FROM gidora_tokens WHERE user_id = $1 RETURNING refresh_enc", u.ID,
	).Scan(&refreshEnc)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), "DELETE FROM gidora_oauth_states WHERE user_id = $1", u.ID); err != nil {
		return err
	}
	if len(refreshEnc) > 0 {
		if refresh, err := open(s.cfg.TokenKey, refreshEnc); err == nil && len(refresh) > 0 {
			s.revokeToken(r.Context(), string(refresh))
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) revokeToken(ctx context.Context, refreshToken string) {
	about, err := s.discover(ctx)
	if err != nil || about.revokeURL == "" {
		return
	}
	form := url.Values{
		"token":           {refreshToken},
		"token_type_hint": {"refresh_token"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, about.revokeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	req.SetBasicAuth(s.cfg.ClientID, s.cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.http.Do(req)
	if err != nil {
		slog.Warn("gidora token revocation failed", "error", err)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

func tokenExpiry(expiresIn int64) time.Time {
	if expiresIn <= 0 {
		return time.Now().Add(time.Hour)
	}
	return time.Now().Add(time.Duration(expiresIn) * time.Second)
}

func (s *Service) exchangeToken(ctx context.Context, tokenURL string, form url.Values) (tokenResponse, error) {
	var out tokenResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return out, err
	}
	req.SetBasicAuth(s.cfg.ClientID, s.cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := readLimited(resp.Body)
	if err != nil {
		return out, err
	}
	if resp.StatusCode != http.StatusOK {
		var problem struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &problem)
		// Everything else, such as a wrong client secret, is no reason to forget
		// what people have connected.
		if problem.Error == "invalid_grant" {
			return out, errGrantRevoked
		}
		return out, fmt.Errorf("gidora token endpoint returned %d %.100q", resp.StatusCode, problem.Error)
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, err
	}
	return out, nil
}

// accessToken returns a valid access token of userID, and renews it if it has
// expired or if Gidora refused it as failedToken. It returns connected=false if
// the person has no grant, or no longer.
//
// Gidora replaces the refresh token each time, and ends the whole grant if an old
// one is used again. So only one request renews: the one that sets renewing_until.
// The others look again until it is done. No database connection is held while
// Gidora answers, so a slow Gidora can't stop the wiki.
func (s *Service) accessToken(ctx context.Context, userID, failedToken string) (token string, connected bool, err error) {
	waiting, cancel := context.WithTimeout(ctx, renewWait)
	defer cancel()
	for {
		var accessEnc, refreshEnc []byte
		var expiresAt time.Time
		err := s.DB.QueryRow(waiting,
			"SELECT access_enc, refresh_enc, expires_at FROM gidora_tokens WHERE user_id = $1", userID,
		).Scan(&accessEnc, &refreshEnc, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		current, err := open(s.cfg.TokenKey, accessEnc)
		if err != nil {
			return "", false, err
		}
		if expiresAt.After(time.Now().Add(refreshSkew)) && (failedToken == "" || string(current) != failedToken) {
			return string(current), true, nil
		}
		claimed, err := s.DB.Exec(waiting,
			`UPDATE gidora_tokens SET renewing_until = now() + $3 * interval '1 second'
			 WHERE user_id = $1 AND access_enc = $2 AND (renewing_until IS NULL OR renewing_until < now())`,
			userID, accessEnc, renewLease.Seconds())
		if err != nil {
			return "", false, err
		}
		if claimed.RowsAffected() == 1 {
			return s.renew(ctx, userID, refreshEnc)
		}
		select {
		case <-waiting.Done():
			return "", false, fmt.Errorf("wait for another request to renew the gidora token: %w", waiting.Err())
		case <-time.After(renewPoll):
		}
	}
}

// renew uses the refresh token, which the caller has claimed. It goes on if the
// reader leaves the page: by then Gidora may have replaced the refresh token, and
// the connection would be lost without the new one.
func (s *Service) renew(ctx context.Context, userID string, refreshEnc []byte) (token string, connected bool, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), renewLimit)
	defer cancel()
	// Someone may have disconnected, or connected again, in the meantime. Then
	// refresh_enc is another one, and none of this is about it.
	forget := func() (string, bool, error) {
		_, err := s.DB.Exec(ctx, "DELETE FROM gidora_tokens WHERE user_id = $1 AND refresh_enc = $2", userID, refreshEnc)
		return "", false, err
	}
	refresh, err := open(s.cfg.TokenKey, refreshEnc)
	if err != nil {
		return "", false, err
	}
	if len(refresh) == 0 {
		return forget()
	}
	var renewed tokenResponse
	about, err := s.discover(ctx)
	if err == nil {
		renewed, err = s.exchangeToken(ctx, about.tokenURL, url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {string(refresh)},
		})
	}
	if errors.Is(err, errGrantRevoked) {
		return forget()
	}
	if err == nil && renewed.AccessToken == "" {
		err = errors.New("gidora returned an empty access token")
	}
	if err != nil {
		slog.Warn("gidora token renewal failed", "error", err)
		// The next request may try at once.
		_, _ = s.DB.Exec(ctx, "UPDATE gidora_tokens SET renewing_until = NULL WHERE user_id = $1 AND refresh_enc = $2", userID, refreshEnc)
		return "", false, err
	}
	next := refreshEnc
	if renewed.RefreshToken != "" {
		if next, err = seal(s.cfg.TokenKey, []byte(renewed.RefreshToken)); err != nil {
			return "", false, err
		}
	}
	accessEnc, err := seal(s.cfg.TokenKey, []byte(renewed.AccessToken))
	if err != nil {
		return "", false, err
	}
	saved, err := s.DB.Exec(ctx,
		`UPDATE gidora_tokens
		 SET access_enc = $3, refresh_enc = $4, expires_at = $5, renewing_until = NULL, updated_at = now()
		 WHERE user_id = $1 AND refresh_enc = $2`,
		userID, refreshEnc, accessEnc, next, tokenExpiry(renewed.ExpiresIn))
	if err != nil {
		return "", false, err
	}
	if saved.RowsAffected() == 0 {
		return "", false, nil
	}
	return renewed.AccessToken, true, nil
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponse {
		return nil, errors.New("gidora response exceeded maximum size")
	}
	return data, nil
}
