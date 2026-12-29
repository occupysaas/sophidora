package server

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/occupysaas/sophidora/internal/auth"
)

const (
	oidcPath = "/api/sophidora/1/oidc"
	callback = oidcPath + "/callback"
	oidcDest = "/some/page?x=1#top"
	waysPath = "/api/sophidora/1/sign-in"
	refused  = "/sign-in?error=oidc-"
)

func TestOIDCSettings(t *testing.T) {
	t.Parallel()
	for _, cfg := range []Config{
		{OIDC: auth.OIDCConfig{Issuer: "https://example.org", ClientID: "app"}},
		{URL: "https://example.org", OIDC: auth.OIDCConfig{Name: "Example"}},
		{URL: "https://example.org", OIDC: auth.OIDCConfig{ClientID: "app"}},
		{URL: "https://example.org", OIDC: auth.OIDCConfig{Issuer: "https://example.org"}},
		{URL: "https://example.org", OIDC: auth.OIDCConfig{Issuer: "http://example.org", ClientID: "app"}},
		{URL: "https://example.org", OIDC: auth.OIDCConfig{Issuer: "https://example.org?bad", ClientID: "app"}},
	} {
		if _, err := New(cfg); err == nil {
			t.Error("accepted invalid settings")
		}
	}
	off := newSite(t).anonymous().want(200, "GET", waysPath, "")
	equal(t, "off", off.at("singleSignOn"), false)
}

type fakeIssuer struct {
	url         string
	secret      string
	key         *rsa.PrivateKey
	down        atomic.Bool
	announces   atomic.Bool // that callbacks have iss
	discoveries atomic.Int32
	exchanges   atomic.Int32
	hold        chan struct{}  // discovery waits until it is closed
	signOut     bool           // the setting here
	more        map[string]any // what else it says about itself
}

func newIssuer(t *testing.T, s *site) *fakeIssuer {
	p := fakeProvider(t)
	s.serve(p)
	return p
}

func fakeProvider(t *testing.T) *fakeIssuer {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeIssuer{key: key, secret: rand.Text()}
	provider := httptest.NewUnstartedServer(p)
	p.url = "http://" + provider.Listener.Addr().String()
	provider.Start()
	t.Cleanup(provider.Close)
	return p
}

// serve starts another server for the site, with this provider.
func (s *site) serve(p *fakeIssuer) {
	s.t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	s.url = "http://" + srv.Listener.Addr().String()
	var err error
	srv.Config.Handler, err = New(Config{URL: s.url, DB: s.db, OIDC: auth.OIDCConfig{Issuer: p.url, ClientID: "app", Name: "Example", SignOut: p.signOut}})
	if err != nil {
		s.t.Fatal(err)
	}
	srv.Start()
	s.t.Cleanup(srv.Close)
}

func (p *fakeIssuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		p.discoveries.Add(1)
		if p.hold != nil {
			<-p.hold
		}
		if p.down.Load() {
			w.WriteHeader(503)
			return
		}
		about := map[string]any{
			"issuer": p.url, "authorization_endpoint": p.url + "/authorize",
			"token_endpoint": p.url + "/token", "jwks_uri": p.url + "/keys",
			"id_token_signing_alg_values_supported":          []string{"RS256", "HS256", "none"},
			"authorization_response_iss_parameter_supported": p.announces.Load(),
		}
		maps.Copy(about, p.more)
		_ = enc.Encode(about)
	case "/keys":
		b64 := base64.RawURLEncoding.EncodeToString
		key := map[string]string{
			"kty": "RSA", "alg": "RS256", "n": b64(p.key.N.Bytes()),
			"e": b64(big.NewInt(int64(p.key.E)).Bytes()),
		}
		_ = enc.Encode(map[string]any{"keys": []any{key}})
	case "/token":
		p.exchanges.Add(1)
		// The fake code carries the nonce, PKCE challenge and test case.
		parts := strings.SplitN(r.PostFormValue("code"), ".", 3)
		verifier := r.PostFormValue("code_verifier")
		hash := sha256.Sum256([]byte(verifier))
		id, secret, basic := r.BasicAuth()
		validClient := !basic && r.PostFormValue("client_id") == "app" || basic && id == "private" && secret == p.secret
		if !validClient || r.PostFormValue("grant_type") != "authorization_code" ||
			len(parts) != 3 || len(verifier) < 43 || base64.RawURLEncoding.EncodeToString(hash[:]) != parts[1] {
			w.WriteHeader(400)
			return
		}
		_ = enc.Encode(map[string]string{"access_token": "access-" + p.secret, "token_type": "Bearer", "id_token": p.token(parts[0], parts[2])})
	default:
		http.NotFound(w, r)
	}
}

func (p *fakeIssuer) token(nonce, scenario string) string {
	now := time.Now()
	claims := map[string]any{
		"iss": p.url, "aud": "app", "sub": "one", "nonce": nonce,
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
		"email": "NOAM@example.com", "email_verified": true,
	}
	alg := "RS256"
	switch scenario {
	case "nonce", "aud", "iss", "azp":
		claims[scenario] = "wrong"
	case "private":
		claims["aud"] = []string{"private", "other"}
		claims["azp"] = "private"
	case "multi":
		claims["aud"] = []string{"app", "other"}
	case "expired":
		claims["exp"] = now.Add(-time.Hour).Unix()
	case "missing":
		delete(claims, "sub")
	case "none", "HS256":
		alg = scenario
	case "false":
		claims["email_verified"] = false
	case "string":
		claims["email_verified"] = "true"
	case "unknown":
		claims["email"] = "missing@example.com"
	case "changed":
		claims["email"] = "ada@example.com"
	case "no-email":
		delete(claims, "email")
		delete(claims, "email_verified")
	case "second":
		claims["sub"] = "two"
	}
	encode := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	data := encode(map[string]string{"alg": alg}) + "." + encode(claims)
	sum := sha256.Sum256([]byte(data))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	switch alg {
	case "none":
		sig = nil
	case "HS256":
		mac := hmac.New(sha256.New, p.key.N.Bytes())
		mac.Write([]byte(data))
		sig = mac.Sum(nil)
	}
	if scenario == "bad-signature" {
		sig[0] ^= 1
	}
	return data + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func redirect(t *testing.T, c *client, path string) *http.Response {
	t.Helper()
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(t.Context(), "GET", c.site.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header = c.header.Clone()
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	equal(t, "redirect", res.StatusCode, 302)
	equal(t, "cache", res.Header.Get("Cache-Control"), "no-store")
	return res
}

func (p *fakeIssuer) start(t *testing.T, c *client, scenario string) (string, *http.Cookie) {
	t.Helper()
	path := oidcPath + "/start?return=" + url.QueryEscape(oidcDest)
	res := redirect(t, c, path)
	if len(res.Cookies()) != 1 {
		t.Fatal("missing attempt cookie")
	}
	cookie := res.Cookies()[0]
	equal(t, "cookie path", cookie.Path, callback)
	equal(t, "lifetime", cookie.MaxAge, 600)
	equal(t, "http only", cookie.HttpOnly, true)
	equal(t, "same site", cookie.SameSite, http.SameSiteLaxMode)
	return p.answer(t, c, res.Header.Get("Location"), scenario), cookie
}

// answer is where the provider sends someone who came to this address.
func (p *fakeIssuer) answer(t *testing.T, c *client, address, scenario string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	equal(t, "provider", u.Scheme+"://"+u.Host+u.Path, p.url+"/authorize")
	equal(t, "callback", q.Get("redirect_uri"), c.site.url+callback)
	equal(t, "PKCE", q.Get("code_challenge_method"), "S256")
	equal(t, "scopes", q.Get("scope"), "openid email profile")
	equal(t, "flow", q.Get("response_type"), "code")
	if q.Get("nonce") == "" || q.Get("state") == "" {
		t.Fatal("missing flow parameters")
	}
	code := q.Get("nonce") + "." + q.Get("code_challenge") + "." + scenario
	return callback + "?" + url.Values{"state": {q.Get("state")}, "code": {code}, "iss": {p.url}}.Encode()
}

func finishOIDC(t *testing.T, c *client, path, want string) {
	t.Helper()
	res := redirect(t, c, path)
	equal(t, "destination", res.Header.Get("Location"), want)
	if len(res.Cookies()) == 0 || res.Cookies()[0].Path != callback || res.Cookies()[0].MaxAge >= 0 {
		t.Error("attempt cookie not cleared")
	}
	if strings.HasPrefix(want, refused) {
		equal(t, "nobody", c.who(), "")
	}
}

func TestOIDC(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	id := s.addUser("noam@example.com", "Noam Levy", false)
	p := newIssuer(t, s)
	p.down.Store(true)
	info := s.anonymous().want(200, "GET", waysPath, "")
	equal(t, "on", info.at("singleSignOn"), true)
	equal(t, "name", info.at("name"), "Example")
	equal(t, "lazy", p.discoveries.Load(), int32(0))
	equal(t, "down", redirect(t, s.anonymous(), oidcPath+"/start").Header.Get("Location"), refused+"unavailable")
	s.signIn("mei@example.com")
	p.down.Store(false)
	for _, bad := range []string{"//example.org", "/\\example.org", "https://example.org", "/\n/evil", "/%2fexample.org", "/a%5Cb", "relative"} {
		equal(t, "unsafe return", redirect(t, s.anonymous(), oidcPath+"/start?return="+url.QueryEscape(bad)).Header.Get("Location"), refused+"refused")
	}
	for _, scenario := range []string{"state", "duplicate", "response-issuer", "error", "nonce", "aud", "multi", "iss", "azp", "missing", "expired", "none", "HS256", "bad-signature", "false", "string", "unknown"} {
		t.Run(scenario, func(t *testing.T) {
			c := s.anonymous()
			path, cookie := p.start(t, c, scenario)
			want := "refused"
			switch scenario {
			case "state":
				path = strings.Replace(path, "state=", "state=x", 1)
			case "duplicate":
				path += "&state=again"
			case "response-issuer":
				path = strings.Replace(path, "iss=", "iss=x", 1)
			case "error":
				path += "&error=denied&error_description=private"
			case "false", "string":
				want = "unverified"
			case "unknown":
				want = "no-account"
			}
			finishOIDC(t, c, path, refused+want)
			if scenario == "state" {
				equal(t, "exchange before state", p.exchanges.Load(), int32(0))
				c.header.Set("Cookie", cookie.Name+"="+cookie.Value)
				finishOIDC(t, c, strings.Replace(path, "state=x", "state=", 1), refused+"expired")
			}
		})
	}
	expired := s.anonymous()
	path, _ := p.start(t, expired, "normal")
	if _, err := s.db.Exec(t.Context(), "UPDATE oidc_attempts SET expires_at = now()"); err != nil {
		t.Fatal(err)
	}
	finishOIDC(t, expired, path, refused+"expired")

	setActive := func(active bool) {
		if _, err := s.db.Exec(t.Context(), "UPDATE users SET active = $1 WHERE id = $2", active, id); err != nil {
			t.Fatal(err)
		}
	}
	setActive(false)
	c := s.anonymous()
	path, _ = p.start(t, c, "second")
	finishOIDC(t, c, path, refused+"inactive")
	setActive(true)
	const dest = oidcDest
	for _, scenario := range []string{"normal", "second", "changed", "no-email", "inactive"} {
		c := s.anonymous()
		path, cookie := p.start(t, c, scenario)
		switch scenario {
		case "second":
			finishOIDC(t, c, path, refused+"no-account")
			continue
		case "no-email":
			if _, err := s.db.Exec(t.Context(), "UPDATE users SET email = $1 WHERE id = $2", "new@example.com", id); err != nil {
				t.Fatal(err)
			}
		case "inactive":
			setActive(false)
			finishOIDC(t, c, path, refused+"inactive")
			continue
		}
		finishOIDC(t, c, path, dest)
		equal(t, "identity", c.want(200, "GET", sessionPath, "").at("user", "id"), id)
		c.want(200, "DELETE", sessionPath, "")
		c.header.Set("Cookie", cookie.Name+"="+cookie.Value)
		finishOIDC(t, c, path, refused+"expired")
	}
	equal(t, "discovery cached", p.discoveries.Load(), int32(2))
}

func TestOIDCConcurrentLinks(t *testing.T) {
	t.Parallel()
	const dest = oidcDest
	for _, tc := range []struct{ other, want string }{
		{"second", refused + "no-account"},
		{"normal", dest}, // the same person in two tabs
	} {
		t.Run(tc.other, func(t *testing.T) {
			s := newSite(t)
			id := s.addUser("noam@example.com", "Noam Levy", false)
			p := newIssuer(t, s)
			// Holding the account makes both attempts look for a link before either saves one.
			hold, err := s.db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = hold.Rollback(t.Context()) }()
			if _, err := hold.Exec(t.Context(), "SELECT FROM users WHERE id = $1 FOR UPDATE", id); err != nil {
				t.Fatal(err)
			}
			results := make(chan string, 2)
			for _, scenario := range []string{"normal", tc.other} {
				c := s.anonymous()
				path, _ := p.start(t, c, scenario)
				go func() {
					res, err := c.http.Get(s.url + path)
					if err != nil {
						results <- err.Error()
						return
					}
					_ = res.Body.Close()
					results <- res.Header.Get("Location")
				}()
			}
			for waiting := 0; waiting < 2; time.Sleep(10 * time.Millisecond) {
				if err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
					t.Fatal(err)
				}
			}
			if err := hold.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
			got := []string{<-results, <-results}
			slices.Sort(got)
			want := []string{dest, tc.want}
			slices.Sort(want)
			equal(t, "results", strings.Join(got, " "), strings.Join(want, " "))
		})
	}
}

func TestOIDCConfidentialClient(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.addUser("noam@example.com", "Noam Levy", false)
	p := newIssuer(t, s)
	const origin = "https://example.org"
	h, err := New(Config{DB: s.db, URL: origin, OIDC: auth.OIDCConfig{Issuer: p.url, ClientID: "private", ClientSecret: p.secret, Name: "Example"}})
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, cookie *http.Cookie) *http.Response {
		req := httptest.NewRequest("GET", path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if strings.Contains(w.Body.String(), p.secret) || strings.Contains(w.Header().Get("Location"), p.secret) {
			t.Fatal("client secret exposed")
		}
		return w.Result()
	}
	start := get(oidcPath+"/start", nil)
	u, err := start.Location()
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	equal(t, "fixed callback", q.Get("redirect_uri"), origin+callback)
	attempt := start.Cookies()[0]
	equal(t, "secure attempt", attempt.Secure, true)
	code := q.Get("nonce") + "." + q.Get("code_challenge") + ".private"
	res := get(callback+"?"+url.Values{"state": {q.Get("state")}, "code": {code}}.Encode(), attempt)
	equal(t, "default return", res.Header.Get("Location"), "/")
	if len(res.Cookies()) != 2 || !res.Cookies()[1].Secure || res.Cookies()[1].Name != "sophidora_session" {
		t.Error("missing secure session")
	}
}
