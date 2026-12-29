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
	ctx, cancel := context.WithTimeout(ctx, httpTimeout)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found != nil {
		return s.found, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
	s.found = &endpoints{
		authURL:     meta.AuthURL,
		tokenURL:    meta.TokenURL,
		revokeURL:   meta.RevokeURL,
		sendsIssuer: meta.SendsIssuer,
	}
	return s.found, nil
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
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		return out, errGrantRevoked
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("gidora token endpoint returned %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, err
	}
	return out, nil
}

// accessToken returns a valid Gidora Bearer token for userID, refreshing it
// atomically under a per-user FOR UPDATE row lock when expired or when
// failedToken was rejected with 401. Returns connected=false if the user has
// no grant or the grant was revoked.
func (s *Service) accessToken(ctx context.Context, userID, failedToken string) (token string, connected bool, err error) {
	if failedToken == "" {
		var accessEnc []byte
		var expiresAt time.Time
		err := s.DB.QueryRow(ctx,
			"SELECT access_enc, expires_at FROM gidora_tokens WHERE user_id = $1", userID,
		).Scan(&accessEnc, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		if expiresAt.After(time.Now().Add(refreshSkew)) {
			plain, err := open(s.cfg.TokenKey, accessEnc)
			if err != nil {
				return "", false, err
			}
			return string(plain), true, nil
		}
	}

	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var accessEnc, refreshEnc []byte
		var expiresAt time.Time
		err := tx.QueryRow(ctx,
			"SELECT access_enc, refresh_enc, expires_at FROM gidora_tokens WHERE user_id = $1 FOR UPDATE", userID,
		).Scan(&accessEnc, &refreshEnc, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			connected = false
			return nil
		}
		if err != nil {
			return err
		}
		currentAccess, err := open(s.cfg.TokenKey, accessEnc)
		if err != nil {
			return err
		}
		// Another request may have already rotated the token while we waited on FOR UPDATE.
		if expiresAt.After(time.Now().Add(refreshSkew)) && (failedToken == "" || string(currentAccess) != failedToken) {
			token = string(currentAccess)
			connected = true
			return nil
		}
		refreshPlain, err := open(s.cfg.TokenKey, refreshEnc)
		if err != nil {
			return err
		}
		if len(refreshPlain) == 0 {
			if _, err := tx.Exec(ctx, "DELETE FROM gidora_tokens WHERE user_id = $1", userID); err != nil {
				return err
			}
			connected = false
			return nil
		}
		about, err := s.discover(ctx)
		if err != nil {
			return err
		}
		refreshed, err := s.exchangeToken(ctx, about.tokenURL, url.Values{
			"grant_type":    {"refresh_token"},
			"refresh_token": {string(refreshPlain)},
		})
		if errors.Is(err, errGrantRevoked) {
			if _, delErr := tx.Exec(ctx, "DELETE FROM gidora_tokens WHERE user_id = $1", userID); delErr != nil {
				return delErr
			}
			connected = false
			return nil
		}
		if err != nil {
			return err
		}
		if refreshed.AccessToken == "" {
			return errors.New("gidora returned an empty access token")
		}
		nextRefresh := string(refreshPlain)
		if refreshed.RefreshToken != "" {
			nextRefresh = refreshed.RefreshToken
		}
		nextAccessEnc, err := seal(s.cfg.TokenKey, []byte(refreshed.AccessToken))
		if err != nil {
			return err
		}
		nextRefreshEnc, err := seal(s.cfg.TokenKey, []byte(nextRefresh))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE gidora_tokens
			 SET access_enc = $2, refresh_enc = $3, expires_at = $4, updated_at = now()
			 WHERE user_id = $1`,
			userID, nextAccessEnc, nextRefreshEnc, tokenExpiry(refreshed.ExpiresIn),
		); err != nil {
			return err
		}
		token = refreshed.AccessToken
		connected = true
		return nil
	})
	return token, connected, err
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
