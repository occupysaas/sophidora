package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/attachments"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

const password = "correct horse battery"

// site is a running server with an administrator, Ada, and a member, Mei.
type site struct {
	t        *testing.T
	url      string
	db       *pgxpool.Pool
	ada, mei string // IDs of the accounts
}

func newSite(t *testing.T) *site {
	t.Helper()
	return newSiteWith(t, nil)
}

// newSiteWith is a site that keeps files as files does.
func newSiteWith(t *testing.T, files *attachments.Service) *site {
	t.Helper()
	return newSiteFrom(t, storetest.New(t), Config{Files: files})
}

func newSiteFrom(t *testing.T, db *pgxpool.Pool, c Config) *site {
	t.Helper()
	if c.Files != nil {
		c.Files.DB = db
	}
	c.App, c.DB = fstest.MapFS{}, db
	handler, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	s := &site{t: t, url: srv.URL, db: db}
	s.ada = s.addUser("ada@example.com", "Ada Bello", true)
	s.mei = s.addUser("mei@example.com", "Mei Tanaka", false)
	return s
}

func (s *site) addUser(email, name string, admin bool) string {
	s.t.Helper()
	id, err := auth.AddUser(s.t.Context(), s.db, auth.User{Email: email, Name: name, Administrator: admin}, password)
	if err != nil {
		s.t.Fatal(err)
	}
	return id
}

// client sends requests as one person.
type client struct {
	site   *site
	http   *http.Client
	header http.Header
}

func (s *site) anonymous() *client {
	jar, _ := cookiejar.New(nil)
	return &client{site: s, http: &http.Client{Jar: jar}, header: http.Header{}}
}

func (s *site) signIn(email string) *client {
	s.t.Helper()
	c := s.anonymous()
	c.want(200, "POST", "/api/sophidora/1/session", fmt.Sprintf(`{"email":%q,"password":%q}`, email, password))
	return c
}

func (s *site) withToken(email, token string) *client {
	c := s.anonymous()
	r := http.Request{Header: c.header}
	r.SetBasicAuth(email, token)
	return c
}

type reply struct {
	t    *testing.T
	body any
}

// at follows map keys and list positions into the answer.
func (r reply) at(path ...any) any {
	r.t.Helper()
	value := r.body
	for _, step := range path {
		switch step := step.(type) {
		case string:
			object, ok := value.(map[string]any)
			if !ok {
				r.t.Fatalf("no %v in %v", path, r.body)
			}
			value = object[step]
		case int:
			list, ok := value.([]any)
			if !ok || step >= len(list) {
				r.t.Fatalf("no %v in %v", path, r.body)
			}
			value = list[step]
		}
	}
	return value
}

// want sends a request and fails the test unless the answer has this status.
func (c *client) want(status int, method, path, body string) reply {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, c.site.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, values := range c.header {
		req.Header[name] = values
	}
	if strings.HasPrefix(body, "--form") {
		req.Header.Set("Content-Type", "multipart/form-data; boundary=form")
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s = %d %s, want %d", method, path, res.StatusCode, data, status)
	}
	out := reply{t: t}
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		out.body = string(data)
	} else if len(data) > 0 {
		if err := json.Unmarshal(data, &out.body); err != nil {
			t.Fatalf("%s %s: %v in %s", method, path, err, data)
		}
	}
	return out
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

const (
	sessionPath = "/api/sophidora/1/session"
	tokensPath  = "/api/sophidora/1/tokens"
)

func (s *site) exec(sql string, args ...any) {
	s.t.Helper()
	if _, err := s.db.Exec(s.t.Context(), sql, args...); err != nil {
		s.t.Fatal(err)
	}
}

// who is the address of the person that c is signed in as, or empty.
func (c *client) who() string {
	c.site.t.Helper()
	user, _ := c.want(200, "GET", sessionPath, "").at("user").(map[string]any)
	email, _ := user["email"].(string)
	return email
}

func TestSessions(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	c := s.anonymous()
	equal(t, "nobody", c.who(), "")
	c.want(401, "GET", tokensPath, "")
	c.want(401, "POST", sessionPath, details("ada@example.com", "wrong"))
	c.want(401, "POST", sessionPath, details("nobody@example.com", password))
	equal(t, "message", c.want(400, "POST", sessionPath, `{"email":`).at("error", "message") != "", true)

	c.want(200, "POST", sessionPath, details(" ADA@example.com ", password))
	now := c.want(200, "GET", sessionPath, "")
	equal(t, "ID", now.at("user", "id"), s.ada)
	equal(t, "ID length", len(s.ada), 32)
	equal(t, "name", now.at("user", "name"), "Ada Bello")
	equal(t, "administrator", now.at("user", "administrator"), true)

	// Signing out ends the session on the server, not only in this browser.
	stolen := s.anonymous()
	req, _ := http.NewRequest("GET", s.url, nil)
	stolen.http.Jar.SetCookies(req.URL, c.http.Jar.Cookies(req.URL))
	equal(t, "copied session", stolen.who(), "ada@example.com")
	equal(t, "no provider", c.want(200, "DELETE", sessionPath, "").at("url"), "")
	equal(t, "signed out", c.who(), "")
	equal(t, "copied session after signing out", stolen.who(), "")
}

func TestSessionsEnd(t *testing.T) {
	t.Parallel()
	for name, sql := range map[string]string{
		"expired":     "UPDATE sessions SET expires_at = now() - interval '1 second'",
		"deactivated": "UPDATE users SET active = false",
	} {
		s := newSite(t)
		c := s.signIn("mei@example.com")
		s.exec(sql)
		equal(t, name, c.who(), "")
	}
	s := newSite(t)
	c := s.signIn("mei@example.com")
	if _, err := auth.SetPassword(t.Context(), s.db, "MEI@example.com", "a new long password", false); err != nil {
		t.Fatal(err)
	}
	equal(t, "new password", c.who(), "")
	c.want(401, "POST", sessionPath, details("mei@example.com", password))
	c.want(200, "POST", sessionPath, details("mei@example.com", "a new long password"))
}

func TestOtherSites(t *testing.T) {
	t.Parallel()
	c := newSite(t).signIn("mei@example.com")
	c.header.Set("Sec-Fetch-Site", "cross-site")
	c.want(403, "DELETE", sessionPath, "")
	c.want(403, "POST", tokensPath, `{"name":"Script"}`)
	c.header.Del("Sec-Fetch-Site")
	equal(t, "still signed in", c.who(), "mei@example.com")
}

func TestTokens(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	mei := s.signIn("mei@example.com")
	equal(t, "field", mei.want(400, "POST", tokensPath, `{"name":" "}`).at("error", "fields", "name") != nil, true)
	made := mei.want(201, "POST", tokensPath, `{"name":"Script"}`)
	token := made.at("token").(string)
	list := mei.want(200, "GET", tokensPath, "")
	equal(t, "name", list.at("tokens", 0, "name"), "Script")
	equal(t, "secret", list.at("tokens", 0, "token"), nil)

	equal(t, "basic", s.withToken("MEI@example.com", token).who(), "mei@example.com")
	bearer := s.anonymous()
	bearer.header.Set("Authorization", "Bearer "+token)
	equal(t, "bearer", bearer.who(), "mei@example.com")
	s.withToken("ada@example.com", token).want(401, "GET", sessionPath, "") // someone else's address
	// A program can't make tokens, and a bad token never falls back to the session.
	bearer.want(403, "POST", tokensPath, `{"name":"More"}`)
	mei.header.Set("Authorization", "Bearer sophidora_wrong")
	mei.want(401, "GET", tokensPath, "")
	mei.header.Del("Authorization")

	path := tokensPath + "/" + made.at("id").(string)
	s.signIn("ada@example.com").want(404, "DELETE", path, "")
	mei.want(404, "DELETE", tokensPath+"/x", "")
	mei.want(204, "DELETE", path, "")
	bearer.want(401, "GET", sessionPath, "")
}
