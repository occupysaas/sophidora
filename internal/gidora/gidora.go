package gidora

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

const (
	Path           = "/api/sophidora/1/gidora"
	callbackPath   = Path + "/callback"
	attemptCookie  = "sophidora_gidora"
	attemptLife    = 10 * time.Minute
	refreshSkew    = 30 * time.Second
	maxResponse    = 2 << 20 // 2 MiB
	maxKeys        = 50
	maxJQL         = 1000
	defaultLimit   = 20
	httpTimeout    = 10 * time.Second
	renewLimit     = 25 * time.Second // finding the address, renewing and saving
	renewLease     = 30 * time.Second // must be longer, or two requests renew at once
	renewWait      = 20 * time.Second
	renewPoll      = 100 * time.Millisecond
	requiredScopes = "read:jira-work offline_access"
)

// Config holds the Gidora integration settings from the environment.
type Config struct {
	URL          string
	ClientID     string
	ClientSecret string
	TokenKey     [keyBytes]byte
	HasTokenKey  bool
	// HTTPClient is optional; when set (for tests), redirects are still disabled.
	HTTPClient *http.Client
}

// Service serves the /api/sophidora/1/gidora/* routes.
type Service struct {
	DB     *pgxpool.Pool
	Config Config
	// Origin is the Sophidora site's public URL without a trailing slash.
	Origin string

	cfg   Config
	on    bool
	http  *http.Client
	mu    sync.Mutex
	found *endpoints
}

var errDisabled = httpapi.Fail(http.StatusNotFound, "Gidora is not configured.")

// Routes validates the configuration and registers all Gidora routes on mux.
// Even when Gidora is disabled, the routes are registered so /status reports
// enabled: false and the contract stays consistent.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) error {
	cfg, on, err := validateConfig(s.Config, s.Origin)
	if err != nil {
		return err
	}
	s.cfg = cfg
	s.on = on
	s.http = safeHTTPClient(cfg.HTTPClient)

	mux.HandleFunc("GET /api/sophidora/1/gidora/status", accounts.Require(s.status))
	mux.HandleFunc("GET /api/sophidora/1/gidora/connect", accounts.RequireSession(s.connect))
	mux.HandleFunc("GET /api/sophidora/1/gidora/callback", accounts.RequireSession(s.callback))
	mux.HandleFunc("DELETE /api/sophidora/1/gidora/connection", accounts.RequireSession(s.disconnect))
	mux.HandleFunc("POST /api/sophidora/1/gidora/issues", accounts.Require(s.issues))
	mux.HandleFunc("POST /api/sophidora/1/gidora/search", accounts.Require(s.search))
	return nil
}

func validateConfig(c Config, origin string) (Config, bool, error) {
	urlStr := strings.TrimSuffix(strings.TrimSpace(c.URL), "/")
	clientID := strings.TrimSpace(c.ClientID)
	clientSecret := strings.TrimSpace(c.ClientSecret)
	anySet := urlStr != "" || clientID != "" || clientSecret != "" || c.HasTokenKey
	if !anySet {
		return Config{}, false, nil
	}
	if urlStr == "" {
		return Config{}, false, errors.New("set SOPHIDORA_GIDORA_URL when configuring Gidora")
	}
	if !secureURL(urlStr) {
		return Config{}, false, errors.New("SOPHIDORA_GIDORA_URL must be an HTTPS URL without query or fragment (HTTP allowed on loopback)")
	}
	if clientID == "" || clientSecret == "" {
		return Config{}, false, errors.New("set both SOPHIDORA_GIDORA_CLIENT_ID and SOPHIDORA_GIDORA_CLIENT_SECRET for Gidora")
	}
	if !c.HasTokenKey {
		return Config{}, false, errors.New("set SOPHIDORA_GIDORA_TOKEN_KEY (32 bytes in hex or base64) for Gidora")
	}
	if strings.TrimSpace(origin) == "" {
		return Config{}, false, errors.New("set SOPHIDORA_URL for Gidora")
	}
	c.URL = urlStr
	c.ClientID = clientID
	c.ClientSecret = clientSecret
	return c, true, nil
}

func safeHTTPClient(base *http.Client) *http.Client {
	var c http.Client
	if base != nil {
		c = *base
	}
	if c.Timeout <= 0 || c.Timeout > httpTimeout {
		c.Timeout = httpTimeout
	}
	// Never follow redirects: outbound calls carry client secrets or viewer tokens.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

func secureURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Contains(raw, "#") || strings.Contains(raw, "?") {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		if host == "localhost" {
			return true
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return true
		}
	}
	return false
}

func sameOrigin(endpoint, base string) bool {
	if !secureURL(endpoint) {
		return false
	}
	eu, err1 := url.Parse(endpoint)
	bu, err2 := url.Parse(base)
	if err1 != nil || err2 != nil {
		return false
	}
	return eu.Scheme == bu.Scheme && strings.EqualFold(eu.Host, bu.Host)
}

func localReturn(path string) bool {
	if len(path) > 2500 || !strings.HasPrefix(path, "/") {
		return false
	}
	decoded, err := url.PathUnescape(path)
	return err == nil && !strings.HasPrefix(decoded, "//") && !strings.Contains(decoded, "\\") && strings.IndexFunc(decoded, unicode.IsControl) < 0
}

func withQuery(dest, key, value string) string {
	u, err := url.Parse(dest)
	if err != nil {
		return "/?" + key + "=" + url.QueryEscape(value)
	}
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
	return u.String()
}

func (s *Service) redirectURI() string {
	return strings.TrimSuffix(s.Origin, "/") + callbackPath
}

func (s *Service) status(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !s.on {
		httpapi.JSON(w, http.StatusOK, api.GidoraStatus{Enabled: false, Url: "", Connected: false})
		return nil
	}
	var connected bool
	if err := s.DB.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM gidora_tokens WHERE user_id = $1)", u.ID).Scan(&connected); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.GidoraStatus{Enabled: true, Url: s.cfg.URL, Connected: connected})
	return nil
}

func newSecret() string { return rand.Text() + rand.Text() }

func stateDigest(state, nonce string) []byte {
	sum := sha256.Sum256([]byte(state + "." + nonce))
	return sum[:]
}

func s256Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
