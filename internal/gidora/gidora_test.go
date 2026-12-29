package gidora_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/gidora"
	"github.com/occupysaas/sophidora/internal/store"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

const testClientID = "sophidora-app"
const testClientSecret = "super-secret-client-value"

func testKey() [32]byte {
	var k [32]byte
	for i := range k {
		k[i] = byte(i + 7)
	}
	return k
}

type fakeIssue struct {
	key            string
	summary        string
	status         string
	statusCategory string
	issueType      string
	assignee       string
	allowed        map[string]bool // gidora username -> visible
}

type fakeGidora struct {
	url string

	mu                 sync.Mutex
	sendsIssuer        bool
	crossOriginToken   string
	redirectAPI        bool
	oversizedAPI       bool
	batchRejectsHidden bool

	// OAuth state
	codes          map[string]fakeCode // code -> details
	accessToUser   map[string]string   // access_token -> gidora user
	refreshToUser  map[string]string   // active refresh_token -> gidora user
	usedRefresh    map[string]bool     // detects reuse -> revokes grant
	revokedTokens  []string
	refreshCalls   atomic.Int32
	refreshDelay   time.Duration
	refuseStatus   int    // of renewals, with
	refuseWith     string // this error
	nextTokenSeq   int
	rejectOnceAuth string // access token rejected once with 401

	issues map[string]fakeIssue
}

type fakeCode struct {
	user      string
	challenge string
	redirect  string
}

func newFakeGidora(t *testing.T) *fakeGidora {
	t.Helper()
	fg := &fakeGidora{
		sendsIssuer:   true,
		codes:         map[string]fakeCode{},
		accessToUser:  map[string]string{},
		refreshToUser: map[string]string{},
		usedRefresh:   map[string]bool{},
		issues: map[string]fakeIssue{
			"DEMO-1": {
				key: "DEMO-1", summary: "Replace brake pads", status: "In Progress",
				statusCategory: "indeterminate", issueType: "Task", assignee: "Ada Bello",
				allowed: map[string]bool{"alice": true, "bob": true},
			},
			"DEMO-2": {
				key: "DEMO-2", summary: "True rear wheel", status: "Done",
				statusCategory: "done", issueType: "Bug", assignee: "Mei Tanaka",
				allowed: map[string]bool{"alice": true, "bob": true},
			},
			"SEC-1": {
				key: "SEC-1", summary: "Restricted security audit", status: "To Do",
				statusCategory: "new", issueType: "Task", assignee: "Ada Bello",
				allowed: map[string]bool{"alice": true},
			},
		},
	}
	srv := httptest.NewUnstartedServer(fg)
	fg.url = "http://" + srv.Listener.Addr().String()
	srv.Start()
	t.Cleanup(srv.Close)
	return fg
}

func (f *fakeGidora) issueCode(user, challenge, redirect string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextTokenSeq++
	code := "code-" + string(rune('a'+f.nextTokenSeq%26)) + "-" + time.Now().Format("150405.000000")
	f.codes[code] = fakeCode{user: user, challenge: challenge, redirect: redirect}
	return code
}

func (f *fakeGidora) mintTokensLocked(user string) (access, refresh string) {
	f.nextTokenSeq++
	n := f.nextTokenSeq
	access = "at-" + user + "-" + string(rune('0'+n%10)) + "-" + time.Now().Format("150405.000000000")
	refresh = "rt-" + user + "-" + string(rune('0'+n%10)) + "-" + time.Now().Format("150405.000000000")
	f.accessToUser[access] = user
	f.refreshToUser[refresh] = user
	return access, refresh
}

func refuseGrant(w http.ResponseWriter) {
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
}

func (f *fakeGidora) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/oauth-authorization-server":
		f.mu.Lock()
		tokenURL := f.url + "/oauth/token"
		if f.crossOriginToken != "" {
			tokenURL = f.crossOriginToken
		}
		sendsIss := f.sendsIssuer
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 f.url,
			"authorization_endpoint": f.url + "/oauth/authorize",
			"token_endpoint":         tokenURL,
			"revocation_endpoint":    f.url + "/oauth/revoke",
			"authorization_response_iss_parameter_supported": sendsIss,
		})
	case "/oauth/token":
		id, secret, ok := r.BasicAuth()
		if !ok || id != testClientID || secret != testClientSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.PostFormValue("grant_type") {
		case "authorization_code":
			code := r.PostFormValue("code")
			verifier := r.PostFormValue("code_verifier")
			redirect := r.PostFormValue("redirect_uri")
			f.mu.Lock()
			entry, exists := f.codes[code]
			delete(f.codes, code)
			f.mu.Unlock()
			if !exists || entry.redirect != redirect || len(verifier) < 43 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			sum := sha256.Sum256([]byte(verifier))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != entry.challenge {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			f.mu.Lock()
			access, refresh := f.mintTokensLocked(entry.user)
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  access,
				"refresh_token": refresh,
				"token_type":    "Bearer",
				"expires_in":    3600,
			})
		case "refresh_token":
			f.refreshCalls.Add(1)
			f.mu.Lock()
			delay := f.refreshDelay
			f.mu.Unlock()
			if delay > 0 {
				time.Sleep(delay)
			}
			f.mu.Lock()
			status, problem := f.refuseStatus, f.refuseWith
			f.mu.Unlock()
			if problem != "" {
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": problem})
				return
			}
			rt := r.PostFormValue("refresh_token")
			f.mu.Lock()
			if f.usedRefresh[rt] {
				// Reuse detection revokes everything for safety.
				f.mu.Unlock()
				refuseGrant(w)
				return
			}
			user, exists := f.refreshToUser[rt]
			if !exists {
				f.mu.Unlock()
				refuseGrant(w)
				return
			}
			delete(f.refreshToUser, rt)
			f.usedRefresh[rt] = true
			access, refresh := f.mintTokensLocked(user)
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  access,
				"refresh_token": refresh,
				"token_type":    "Bearer",
				"expires_in":    3600,
			})
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	case "/oauth/revoke":
		id, secret, ok := r.BasicAuth()
		if !ok || id != testClientID || secret != testClientSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = r.ParseForm()
		tok := r.PostFormValue("token")
		f.mu.Lock()
		f.revokedTokens = append(f.revokedTokens, tok)
		delete(f.refreshToUser, tok)
		f.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	case "/rest/api/3/search/jql":
		user, ok := f.bearerUser(w, r)
		if !ok {
			return
		}
		f.mu.Lock()
		redir := f.redirectAPI
		oversized := f.oversizedAPI
		batchReject := f.batchRejectsHidden
		f.mu.Unlock()
		if redir {
			http.Redirect(w, r, "http://127.0.0.1:1/steal", http.StatusFound)
			return
		}
		if oversized {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(bytes.Repeat([]byte(" "), (2<<20)+100))
			return
		}
		var req struct {
			JQL        string `json:"jql"`
			MaxResults int    `json:"maxResults"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if strings.Contains(req.JQL, "badfield") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"errorMessages": []string{"Field 'badfield' does not exist."}})
			return
		}
		var matched []map[string]any
		if strings.HasPrefix(req.JQL, "key IN (") && strings.HasSuffix(req.JQL, ")") {
			inside := strings.TrimSuffix(strings.TrimPrefix(req.JQL, "key IN ("), ")")
			for _, raw := range strings.Split(inside, ",") {
				key := strings.TrimSpace(raw)
				f.mu.Lock()
				iss, exists := f.issues[key]
				f.mu.Unlock()
				if !exists {
					if batchReject {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusBadRequest)
						_ = json.NewEncoder(w).Encode(map[string]any{"errorMessages": []string{"An issue with key '" + key + "' does not exist."}})
						return
					}
					continue
				}
				if iss.allowed[user] {
					matched = append(matched, beanOf(iss))
				}
			}
		} else {
			for _, key := range []string{"DEMO-1", "DEMO-2", "SEC-1"} {
				f.mu.Lock()
				iss := f.issues[key]
				f.mu.Unlock()
				if iss.allowed[user] {
					matched = append(matched, beanOf(iss))
				}
			}
		}
		isLast := true
		nextToken := ""
		if req.MaxResults > 0 && len(matched) > req.MaxResults {
			matched = matched[:req.MaxResults]
			isLast = false
			nextToken = "next-1"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issues":        matched,
			"isLast":        isLast,
			"nextPageToken": nextToken,
		})
	default:
		if key, ok := strings.CutPrefix(r.URL.Path, "/rest/api/3/issue/"); ok {
			user, authed := f.bearerUser(w, r)
			if !authed {
				return
			}
			f.mu.Lock()
			iss, exists := f.issues[key]
			f.mu.Unlock()
			if !exists || !iss.allowed[user] {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(beanOf(iss))
			return
		}
		http.NotFound(w, r)
	}
}

func (f *fakeGidora) bearerUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tok == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rejectOnceAuth != "" && tok == f.rejectOnceAuth {
		f.rejectOnceAuth = ""
		w.WriteHeader(http.StatusUnauthorized)
		return "", false
	}
	user, exists := f.accessToUser[tok]
	if !exists {
		w.WriteHeader(http.StatusUnauthorized)
		return "", false
	}
	return user, true
}

func beanOf(i fakeIssue) map[string]any {
	return map[string]any{
		"key": i.key,
		"fields": map[string]any{
			"summary":   i.summary,
			"status":    map[string]any{"name": i.status, "statusCategory": map[string]any{"key": i.statusCategory}},
			"issuetype": map[string]any{"name": i.issueType},
			"assignee":  map[string]any{"displayName": i.assignee},
		},
	}
}

type harness struct {
	t      *testing.T
	db     *pgxpool.Pool
	url    string
	gidora *fakeGidora
	alice  string
	bob    string
	carol  string
}

func newHarness(t *testing.T, enabled bool) *harness {
	t.Helper()
	db, err := store.Open(t.Context(), storetest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	alice, err := auth.AddUser(t.Context(), db, auth.User{Email: "alice@example.com", Name: "Alice", Administrator: true}, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := auth.AddUser(t.Context(), db, auth.User{Email: "bob@example.com", Name: "Bob"}, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	carol, err := auth.AddUser(t.Context(), db, auth.User{Email: "carol@example.com", Name: "Carol"}, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}

	var fg *fakeGidora
	var cfg gidora.Config
	if enabled {
		fg = newFakeGidora(t)
		cfg = gidora.Config{
			URL:          fg.url,
			ClientID:     testClientID,
			ClientSecret: testClientSecret,
			TokenKey:     testKey(),
			HasTokenKey:  true,
		}
	}

	srv := httptest.NewUnstartedServer(nil)
	siteURL := "http://" + srv.Listener.Addr().String()
	mux := http.NewServeMux()
	accounts := &auth.Service{DB: db, Origin: func(*http.Request) string { return siteURL }}
	accounts.Routes(mux)
	if err := (&gidora.Service{DB: db, Config: cfg, Origin: siteURL}).Routes(mux, accounts); err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = mux
	srv.Start()
	t.Cleanup(srv.Close)

	return &harness{t: t, db: db, url: siteURL, gidora: fg, alice: alice, bob: bob, carol: carol}
}

func (h *harness) signIn(email string) *http.Client {
	h.t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	body := `{"email":"` + email + `","password":"correct horse battery"}`
	resp, err := client.Post(h.url+"/api/sophidora/1/session", "application/json", strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		h.t.Fatalf("signIn %s: status %d", email, resp.StatusCode)
	}
	return client
}

func (h *harness) do(c *http.Client, method, path, body string) (*http.Response, []byte) {
	h.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, h.url+path, r)
	if err != nil {
		h.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, data
}

func (h *harness) connectUser(c *http.Client, gidoraUser, returnTo string) {
	h.t.Helper()
	resp, _ := h.do(c, "GET", "/api/sophidora/1/gidora/connect?returnTo="+url.QueryEscape(returnTo), "")
	if resp.StatusCode != http.StatusFound {
		h.t.Fatalf("connect status = %d, want 302", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		h.t.Fatal(err)
	}
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		h.t.Fatalf("missing S256 PKCE params in %s", loc)
	}
	code := h.gidora.issueCode(gidoraUser, q.Get("code_challenge"), q.Get("redirect_uri"))
	cb := "/api/sophidora/1/gidora/callback?state=" + url.QueryEscape(q.Get("state")) +
		"&code=" + url.QueryEscape(code) +
		"&iss=" + url.QueryEscape(h.gidora.url)
	cbResp, _ := h.do(c, "GET", cb, "")
	if cbResp.StatusCode != http.StatusFound || cbResp.Header.Get("Location") != returnTo {
		h.t.Fatalf("callback = %d -> %q, want 302 -> %q", cbResp.StatusCode, cbResp.Header.Get("Location"), returnTo)
	}
}

func TestConfigValidation(t *testing.T) {
	t.Parallel()
	validKey := testKey()
	cases := []struct {
		name   string
		origin string
		cfg    gidora.Config
		wantOK bool
	}{
		{"all empty (disabled)", "", gidora.Config{}, true},
		{"valid https", "https://wiki.example.org", gidora.Config{URL: "https://tracker.example.org/", ClientID: "c", ClientSecret: "s", TokenKey: validKey, HasTokenKey: true}, true},
		{"valid loopback http", "http://127.0.0.1:8080", gidora.Config{URL: "http://127.0.0.1:9000", ClientID: "c", ClientSecret: "s", TokenKey: validKey, HasTokenKey: true}, true},
		{"missing url", "https://wiki.example.org", gidora.Config{ClientID: "c", ClientSecret: "s", TokenKey: validKey, HasTokenKey: true}, false},
		{"insecure remote http", "https://wiki.example.org", gidora.Config{URL: "http://tracker.example.org", ClientID: "c", ClientSecret: "s", TokenKey: validKey, HasTokenKey: true}, false},
		{"url with query", "https://wiki.example.org", gidora.Config{URL: "https://tracker.example.org?x=1", ClientID: "c", ClientSecret: "s", TokenKey: validKey, HasTokenKey: true}, false},
		{"missing secret", "https://wiki.example.org", gidora.Config{URL: "https://tracker.example.org", ClientID: "c", TokenKey: validKey, HasTokenKey: true}, false},
		{"missing token key", "https://wiki.example.org", gidora.Config{URL: "https://tracker.example.org", ClientID: "c", ClientSecret: "s"}, false},
		{"missing SOPHIDORA_URL", "", gidora.Config{URL: "https://tracker.example.org", ClientID: "c", ClientSecret: "s", TokenKey: validKey, HasTokenKey: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mux := http.NewServeMux()
			err := (&gidora.Service{Config: tc.cfg, Origin: tc.origin}).Routes(mux, &auth.Service{})
			if (err == nil) != tc.wantOK {
				t.Errorf("Routes() err = %v, wantOK = %v", err, tc.wantOK)
			}
		})
	}
}

func TestDisabledAndAnonymousAccess(t *testing.T) {
	t.Parallel()
	h := newHarness(t, false)
	anon := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, ep := range [][3]string{
		{"GET", "/api/sophidora/1/gidora/status", ""},
		{"GET", "/api/sophidora/1/gidora/connect", ""},
		{"GET", "/api/sophidora/1/gidora/callback", ""},
		{"DELETE", "/api/sophidora/1/gidora/connection", ""},
		{"POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1"]}`},
		{"POST", "/api/sophidora/1/gidora/search", `{"jql":"project = DEMO"}`},
	} {
		resp, _ := h.do(anon, ep[0], ep[1], ep[2])
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("anon %s %s = %d, want 401", ep[0], ep[1], resp.StatusCode)
		}
	}

	alice := h.signIn("alice@example.com")
	resp, data := h.do(alice, "GET", "/api/sophidora/1/gidora/status", "")
	if resp.StatusCode != 200 || !strings.Contains(string(data), `"enabled":false`) {
		t.Fatalf("status = %d %s", resp.StatusCode, data)
	}
	for _, ep := range [][3]string{
		{"GET", "/api/sophidora/1/gidora/connect", ""},
		{"GET", "/api/sophidora/1/gidora/callback", ""},
		{"DELETE", "/api/sophidora/1/gidora/connection", ""},
		{"POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1"]}`},
		{"POST", "/api/sophidora/1/gidora/search", `{"jql":"project = DEMO"}`},
	} {
		r, _ := h.do(alice, ep[0], ep[1], ep[2])
		if r.StatusCode != http.StatusNotFound {
			t.Errorf("disabled %s %s = %d, want 404", ep[0], ep[1], r.StatusCode)
		}
	}
}

func TestOAuthFlowSecurityAndDisconnect(t *testing.T) {
	t.Parallel()
	h := newHarness(t, true)
	alice := h.signIn("alice@example.com")
	bob := h.signIn("bob@example.com")

	// Open redirects must be rejected.
	for _, bad := range []string{"//evil.example", "https://evil.example/x", `/\evil.example`, "/%2f%2fevil.example", "/bad\r\n"} {
		resp, _ := h.do(alice, "GET", "/api/sophidora/1/gidora/connect?returnTo="+url.QueryEscape(bad), "")
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/?gidora=error" {
			t.Errorf("returnTo=%q gave %d -> %q, want 302 -> /?gidora=error", bad, resp.StatusCode, resp.Header.Get("Location"))
		}
	}

	// API token callers cannot invoke browser OAuth connect/callback/disconnect.
	tokResp, tokData := h.do(alice, "POST", "/api/sophidora/1/tokens", `{"name":"cli"}`)
	if tokResp.StatusCode != 201 {
		t.Fatalf("create token: %d %s", tokResp.StatusCode, tokData)
	}
	var tokObj struct{ Token string }
	_ = json.Unmarshal(tokData, &tokObj)
	apiClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, ep := range [][2]string{{"GET", "/api/sophidora/1/gidora/connect"}, {"GET", "/api/sophidora/1/gidora/callback"}, {"DELETE", "/api/sophidora/1/gidora/connection"}} {
		req, _ := http.NewRequest(ep[0], h.url+ep[1], nil)
		req.Header.Set("Authorization", "Bearer "+tokObj.Token)
		resp, err := apiClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("api token %s %s = %d, want 403", ep[0], ep[1], resp.StatusCode)
		}
	}

	// Cross-user state theft: Alice starts connect, Bob tries to replay state + cookie.
	startResp, _ := h.do(alice, "GET", "/api/sophidora/1/gidora/connect?returnTo=/pages/42", "")
	if startResp.StatusCode != http.StatusFound {
		t.Fatalf("start status = %d", startResp.StatusCode)
	}
	authLoc, _ := url.Parse(startResp.Header.Get("Location"))
	state := authLoc.Query().Get("state")
	code := h.gidora.issueCode("alice", authLoc.Query().Get("code_challenge"), authLoc.Query().Get("redirect_uri"))

	// Bob sends Alice's state and even copies Alice's gidora cookie; user_id check must block it!
	u, _ := url.Parse(h.url + "/api/sophidora/1/gidora/callback")
	req, _ := http.NewRequest("GET", h.url+"/api/sophidora/1/gidora/callback?state="+url.QueryEscape(state)+"&code="+url.QueryEscape(code)+"&iss="+url.QueryEscape(h.gidora.url), nil)
	for _, c := range bob.Jar.Cookies(u) {
		req.AddCookie(c)
	}
	for _, c := range alice.Jar.Cookies(u) {
		if c.Name == "sophidora_gidora" {
			req.AddCookie(c)
		}
	}
	stealResp, err := apiClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = stealResp.Body.Close()
	if stealResp.StatusCode != http.StatusFound || stealResp.Header.Get("Location") != "/?gidora=expired" {
		t.Fatalf("cross-user callback = %d -> %q, want 302 -> /?gidora=expired", stealResp.StatusCode, stealResp.Header.Get("Location"))
	}

	// Wrong issuer must be rejected and consume Alice's single-use state.
	badIss, _ := h.do(alice, "GET", "/api/sophidora/1/gidora/callback?state="+url.QueryEscape(state)+"&code="+url.QueryEscape(code)+"&iss=https://evil.example", "")
	if badIss.StatusCode != http.StatusFound || badIss.Header.Get("Location") != "/pages/42?gidora=error" {
		t.Fatalf("wrong iss = %d -> %q, want 302 -> /pages/42?gidora=error", badIss.StatusCode, badIss.Header.Get("Location"))
	}

	// Access denied redirects cleanly with ?gidora=denied.
	startResp2, _ := h.do(alice, "GET", "/api/sophidora/1/gidora/connect?returnTo=/pages/42", "")
	state2 := mustQuery(t, startResp2.Header.Get("Location"), "state")
	denied, _ := h.do(alice, "GET", "/api/sophidora/1/gidora/callback?state="+url.QueryEscape(state2)+"&error=access_denied", "")
	if denied.StatusCode != http.StatusFound || denied.Header.Get("Location") != "/pages/42?gidora=denied" {
		t.Fatalf("access_denied = %d -> %q", denied.StatusCode, denied.Header.Get("Location"))
	}

	// Full happy path connect + verify tokens are encrypted at rest in DB.
	h.connectUser(alice, "alice", "/pages/42")
	var accessEnc, refreshEnc []byte
	if err := h.db.QueryRow(t.Context(), "SELECT access_enc, refresh_enc FROM gidora_tokens WHERE user_id = $1", h.alice).Scan(&accessEnc, &refreshEnc); err != nil {
		t.Fatalf("read gidora_tokens: %v", err)
	}
	if bytes.Contains(accessEnc, []byte("at-alice-")) || bytes.Contains(refreshEnc, []byte("rt-alice-")) {
		t.Fatal("plaintext OAuth token found in gidora_tokens")
	}

	// Status shows connected for Alice, NOT connected for Bob.
	_, aStat := h.do(alice, "GET", "/api/sophidora/1/gidora/status", "")
	_, bStat := h.do(bob, "GET", "/api/sophidora/1/gidora/status", "")
	if !strings.Contains(string(aStat), `"connected":true`) || !strings.Contains(string(bStat), `"connected":false`) {
		t.Fatalf("statuses: alice=%s bob=%s", aStat, bStat)
	}

	// Disconnect revokes refresh token at Gidora and removes DB row.
	delResp, _ := h.do(alice, "DELETE", "/api/sophidora/1/gidora/connection", "")
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("disconnect = %d, want 204", delResp.StatusCode)
	}
	h.gidora.mu.Lock()
	revoked := len(h.gidora.revokedTokens)
	h.gidora.mu.Unlock()
	if revoked != 1 {
		t.Fatalf("revoked count = %d, want 1", revoked)
	}
	_, aStatAfter := h.do(alice, "GET", "/api/sophidora/1/gidora/status", "")
	if !strings.Contains(string(aStatAfter), `"connected":false`) {
		t.Fatalf("status after disconnect = %s", aStatAfter)
	}
}

func TestPerUserIsolationIssuesAndSearch(t *testing.T) {
	t.Parallel()
	h := newHarness(t, true)
	alice := h.signIn("alice@example.com")
	bob := h.signIn("bob@example.com")
	carol := h.signIn("carol@example.com")

	h.connectUser(alice, "alice", "/")
	h.connectUser(bob, "bob", "/")

	// Alice sees both DEMO-1 and restricted SEC-1.
	resp, data := h.do(alice, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1","SEC-1","DEMO-1"]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("alice issues = %d %s", resp.StatusCode, data)
	}
	var aOut struct {
		Connected bool `json:"connected"`
		Issues    map[string]struct {
			Key, Summary, Status, StatusCategory, IssueType, Assignee, URL string
		} `json:"issues"`
	}
	_ = json.Unmarshal(data, &aOut)
	if !aOut.Connected || len(aOut.Issues) != 2 || aOut.Issues["SEC-1"].Summary != "Restricted security audit" {
		t.Fatalf("alice issues unexpected: %+v", aOut)
	}
	if aOut.Issues["DEMO-1"].URL != h.gidora.url+"/browse/DEMO-1" {
		t.Fatalf("issue url = %q", aOut.Issues["DEMO-1"].URL)
	}

	// Bob must NEVER see Alice's restricted SEC-1 issue.
	resp, data = h.do(bob, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1","SEC-1"]}`)
	if resp.StatusCode != 200 {
		t.Fatalf("bob issues = %d %s", resp.StatusCode, data)
	}
	if strings.Contains(string(data), "SEC-1") || strings.Contains(string(data), "Restricted") {
		t.Fatalf("Bob leaked restricted issue: %s", data)
	}
	if !strings.Contains(string(data), `"DEMO-1"`) {
		t.Fatalf("Bob did not see DEMO-1: %s", data)
	}

	// Carol is unconnected -> connected: false, empty issues.
	resp, data = h.do(carol, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1"]}`)
	if resp.StatusCode != 200 || !strings.Contains(string(data), `"connected":false`) {
		t.Fatalf("carol issues = %d %s", resp.StatusCode, data)
	}

	// Fallback when Gidora rejects batch key IN with an unknown key.
	h.gidora.mu.Lock()
	h.gidora.batchRejectsHidden = true
	h.gidora.mu.Unlock()
	resp, data = h.do(bob, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1","GONE-99"]}`)
	if resp.StatusCode != 200 || !strings.Contains(string(data), `"DEMO-1"`) || strings.Contains(string(data), "GONE-99") {
		t.Fatalf("fallback batch = %d %s", resp.StatusCode, data)
	}

	// Validation on keys.
	for _, bad := range []string{`{"keys":[]}`, `{"keys":["bad-1"]}`, `{"keys":["PROJ-0"]}`, `{"keys":["DEMO-1 OR 1=1"]}`} {
		r, _ := h.do(alice, "POST", "/api/sophidora/1/gidora/issues", bad)
		if r.StatusCode != 400 {
			t.Errorf("issues %s = %d, want 400", bad, r.StatusCode)
		}
	}

	// JQL Search: limit + hasMore + per-user filtering + structured 400 error.
	resp, data = h.do(alice, "POST", "/api/sophidora/1/gidora/search", `{"jql":"project = DEMO","limit":2}`)
	if resp.StatusCode != 200 {
		t.Fatalf("alice search = %d %s", resp.StatusCode, data)
	}
	var sOut struct {
		Connected bool `json:"connected"`
		Issues    []struct{ Key string }
		HasMore   bool `json:"hasMore"`
	}
	_ = json.Unmarshal(data, &sOut)
	if !sOut.Connected || len(sOut.Issues) != 2 || !sOut.HasMore {
		t.Fatalf("alice search unexpected: %+v", sOut)
	}

	// Bob's JQL search must not include SEC-1.
	resp, data = h.do(bob, "POST", "/api/sophidora/1/gidora/search", `{"jql":"project = DEMO","limit":20}`)
	if resp.StatusCode != 200 || strings.Contains(string(data), "SEC-1") {
		t.Fatalf("bob search = %d %s", resp.StatusCode, data)
	}

	// Bad JQL returns structured 400 with Gidora's error message.
	resp, data = h.do(alice, "POST", "/api/sophidora/1/gidora/search", `{"jql":"badfield = 1"}`)
	if resp.StatusCode != 400 || !strings.Contains(string(data), "badfield") {
		t.Fatalf("bad jql = %d %s", resp.StatusCode, data)
	}

	// Invalid search params.
	for _, bad := range []string{`{"jql":""}`, `{"jql":"   "}`, `{"jql":"x","limit":0}`, `{"jql":"x","limit":51}`} {
		r, _ := h.do(alice, "POST", "/api/sophidora/1/gidora/search", bad)
		if r.StatusCode != 400 {
			t.Errorf("search %s = %d, want 400", bad, r.StatusCode)
		}
	}

	// Deactivating a user deletes their Gidora tokens.
	if err := auth.SetActive(t.Context(), h.db, "bob@example.com", false); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := h.db.QueryRow(t.Context(), "SELECT count(*) FROM gidora_tokens WHERE user_id = $1", h.bob).Scan(&count); err != nil || count != 0 {
		t.Fatalf("bob tokens after deactivate = %d, err = %v", count, err)
	}
}

func TestConcurrentRefreshSerialization(t *testing.T) {
	t.Parallel()
	h := newHarness(t, true)
	alice := h.signIn("alice@example.com")
	h.connectUser(alice, "alice", "/")

	// Force token to appear expired and add slight refresh latency so concurrent
	// requests overlap.
	if _, err := h.db.Exec(t.Context(), "UPDATE gidora_tokens SET expires_at = now() - interval '1 minute' WHERE user_id = $1", h.alice); err != nil {
		t.Fatal(err)
	}
	h.gidora.mu.Lock()
	h.gidora.refreshDelay = 40 * time.Millisecond
	h.gidora.mu.Unlock()

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan string, workers)
	for range workers {
		wg.Go(func() {
			resp, data := h.do(alice, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1"]}`)
			if resp.StatusCode != 200 || !strings.Contains(string(data), `"connected":true`) || !strings.Contains(string(data), `"DEMO-1"`) {
				errs <- string(data)
			}
		})
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Errorf("concurrent worker failed: %s", msg)
	}
	if got := h.gidora.refreshCalls.Load(); got != 1 {
		t.Fatalf("refresh calls = %d, want exactly 1", got)
	}

	// Test 401 retry & revoked grant cleanup: revoke all active access and refresh tokens for Alice on Gidora.
	h.gidora.mu.Lock()
	for tok, u := range h.gidora.accessToUser {
		if u == "alice" {
			delete(h.gidora.accessToUser, tok)
		}
	}
	h.gidora.refreshToUser = map[string]string{}
	h.gidora.mu.Unlock()

	resp, data := h.do(alice, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1"]}`)
	if resp.StatusCode != 200 || !strings.Contains(string(data), `"connected":false`) {
		t.Fatalf("revoked grant = %d %s, want connected:false", resp.StatusCode, data)
	}
}

func TestSSRFRedirectAndSizeLimits(t *testing.T) {
	t.Parallel()
	// 1. Cross-origin token_endpoint in discovery must be rejected.
	h1 := newHarness(t, true)
	h1.gidora.mu.Lock()
	h1.gidora.crossOriginToken = "https://evil.example/oauth/token"
	h1.gidora.mu.Unlock()
	alice1 := h1.signIn("alice@example.com")
	resp, _ := h1.do(alice1, "GET", "/api/sophidora/1/gidora/connect?returnTo=/pages/1", "")
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/pages/1?gidora=unavailable" {
		t.Fatalf("cross-origin discovery = %d -> %q, want 302 -> /pages/1?gidora=unavailable", resp.StatusCode, resp.Header.Get("Location"))
	}

	// 2. Redirect on Gidora API must not be followed.
	h2 := newHarness(t, true)
	alice2 := h2.signIn("alice@example.com")
	h2.connectUser(alice2, "alice", "/")
	h2.gidora.mu.Lock()
	h2.gidora.redirectAPI = true
	h2.gidora.mu.Unlock()
	resp, _ = h2.do(alice2, "POST", "/api/sophidora/1/gidora/issues", `{"keys":["DEMO-1"]}`)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("redirected API = %d, want 502", resp.StatusCode)
	}

	// 3. Oversized response (> 2 MiB) must be rejected.
	h2.gidora.mu.Lock()
	h2.gidora.redirectAPI = false
	h2.gidora.oversizedAPI = true
	h2.gidora.mu.Unlock()
	resp, _ = h2.do(alice2, "POST", "/api/sophidora/1/gidora/search", `{"jql":"project = DEMO"}`)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("oversized API = %d, want 502", resp.StatusCode)
	}
}

func mustQuery(t *testing.T, rawURL, param string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	v := u.Query().Get(param)
	if v == "" {
		t.Fatalf("missing %s in %s", param, rawURL)
	}
	return v
}

// Keep context import used cleanly if needed in future subtests.
var _ = context.Background

func (h *harness) expire() {
	h.t.Helper()
	if _, err := h.db.Exec(h.t.Context(), "UPDATE gidora_tokens SET expires_at = now() - interval '1 minute'"); err != nil {
		h.t.Fatal(err)
	}
}

const askDemo = `{"keys":["DEMO-1"]}`

// Only Gidora's word that the grant is gone may end a connection.
func TestRenewalProblemsKeepTheConnection(t *testing.T) {
	t.Parallel()
	h := newHarness(t, true)
	alice := h.signIn("alice@example.com")
	h.connectUser(alice, "alice", "/")
	for status, problem := range map[int]string{401: "invalid_client", 400: "temporarily_unavailable", 503: "server_error"} {
		h.expire()
		h.gidora.mu.Lock()
		h.gidora.refuseStatus, h.gidora.refuseWith = status, problem
		h.gidora.mu.Unlock()
		if resp, data := h.do(alice, "POST", gidora.Path+"/issues", askDemo); resp.StatusCode != 502 {
			t.Errorf("%s = %d %s, want 502", problem, resp.StatusCode, data)
		}
		h.gidora.mu.Lock()
		h.gidora.refuseWith = ""
		h.gidora.mu.Unlock()
		if _, data := h.do(alice, "POST", gidora.Path+"/issues", askDemo); !strings.Contains(string(data), `"connected":true`) {
			t.Errorf("after %s: %s, want it to work again", problem, data)
		}
	}
}

func TestLeavingDuringRenewalKeepsTheConnection(t *testing.T) {
	t.Parallel()
	h := newHarness(t, true)
	alice := h.signIn("alice@example.com")
	h.connectUser(alice, "alice", "/")
	h.expire()
	h.gidora.mu.Lock()
	h.gidora.refreshDelay = 300 * time.Millisecond
	h.gidora.mu.Unlock()

	ctx, leave := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, "POST", h.url+gidora.Path+"/issues", strings.NewReader(askDemo))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	go func() {
		for h.gidora.refreshCalls.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		leave()
	}()
	if resp, err := alice.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatal("the request ended before anyone left")
	}
	if _, data := h.do(alice, "POST", gidora.Path+"/issues", askDemo); !strings.Contains(string(data), `"connected":true`) {
		t.Errorf("the next request: %s, want it connected", data)
	}
	if got := h.gidora.refreshCalls.Load(); got != 1 {
		t.Errorf("renewed %d times, want once", got)
	}
}

// While Gidora doesn't answer, requests for it must not hold the connections to
// the database that everyone needs.
func TestSlowGidoraHoldsNoDatabaseConnections(t *testing.T) {
	t.Parallel()
	h := newHarness(t, true)
	alice := h.signIn("alice@example.com")
	h.connectUser(alice, "alice", "/")
	h.expire()
	h.gidora.mu.Lock()
	h.gidora.refreshDelay = time.Second
	h.gidora.mu.Unlock()

	var wg sync.WaitGroup
	for range h.db.Config().MaxConns + 2 {
		wg.Go(func() { h.do(alice, "POST", gidora.Path+"/issues", askDemo) })
	}
	for h.gidora.refreshCalls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	// Gidora is busy now. Every connection must be free at some time before it ends.
	free := false
	for h.gidora.minted() == 1 && !free {
		free = h.db.Stat().AcquiredConns() == 0
		time.Sleep(time.Millisecond)
	}
	if !free {
		t.Error("connections to the database were held while Gidora was busy")
	}
	wg.Wait()
	if got := h.gidora.refreshCalls.Load(); got != 1 {
		t.Errorf("renewed %d times, want once", got)
	}
}

// minted says how often Gidora gave out tokens.
func (f *fakeGidora) minted() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.accessToUser)
}
