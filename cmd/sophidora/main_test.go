package main

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/store/storetest"
)

func TestRunServesUntilCancelled(t *testing.T) {
	t.Setenv("SOPHIDORA_ADDR", "127.0.0.1:0")
	t.Setenv("SOPHIDORA_DATABASE_URL", storetest.URL(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := false
	err := run(ctx, func(address string) {
		// The listener is open already, so this waits until run serves.
		go func() {
			defer cancel()
			res, err := http.Get(address + "/healthz")
			if err != nil {
				t.Error(err)
				return
			}
			defer func() { _ = res.Body.Close() }()
			served = res.StatusCode == http.StatusOK
		}()
	})
	if err != nil {
		t.Fatalf("run = %v, want a clean stop", err)
	}
	if !served {
		t.Error("the server didn't answer")
	}
}

func TestRunRefusesBadSettings(t *testing.T) {
	tests := []struct{ name, addr, database, url, want string }{
		{"address", "not an address", "postgres://localhost/x", "", "listen"},
		{"no database", "127.0.0.1:0", "", "", "SOPHIDORA_DATABASE_URL"},
		{"site with a path", "127.0.0.1:0", "postgres://localhost/x", "https://example.com/sophidora", "SOPHIDORA_URL"},
		{"site without a scheme", "127.0.0.1:0", "postgres://localhost/x", "example.com", "SOPHIDORA_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SOPHIDORA_ADDR", tt.addr)
			t.Setenv("SOPHIDORA_DATABASE_URL", tt.database)
			t.Setenv("SOPHIDORA_URL", tt.url)
			err := run(t.Context(), func(string) { t.Error("it started") })
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run = %v, want an error about %s", err, tt.want)
			}
		})
	}
}

func TestUnencrypted(t *testing.T) {
	t.Parallel()
	for site, want := range map[string]bool{
		"": false, "https://sophidora.example.com": false, "http://localhost:8080": false, "http://127.0.0.1:8080": false, "http://[::1]:8080": false,
		"http://sophidora.example.com": true, "http://192.168.1.5:8080": true, "http://localhost.example.com": true,
	} {
		if got := unencrypted(site); got != want {
			t.Errorf("unencrypted(%q) = %v, want %v", site, got, want)
		}
	}
}

func TestRunRefusesIncompleteSettings(t *testing.T) {
	for name, tt := range map[string]struct{ variable, value, want string }{
		"file size": {"SOPHIDORA_FILE_MB", "2000", "SOPHIDORA_FILE_MB"},
		"bucket":    {"SOPHIDORA_S3_URL", "https://s3.example.com/bucket", "SOPHIDORA_S3_"},
		"provider":  {"SOPHIDORA_OIDC_CLIENT_SECRET", "hidden", "SOPHIDORA_OIDC_CLIENT_ID"},
		"sign out":  {"SOPHIDORA_OIDC_SIGN_OUT", "perhaps", "SOPHIDORA_OIDC_SIGN_OUT"},
		"mail":      {"SOPHIDORA_SMTP_PASSWORD", "hidden", "SOPHIDORA_SMTP_ADDR"},
		"a proxy":   {"SOPHIDORA_PROXIES", "10.0.0.1", "SOPHIDORA_PROXIES"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("SOPHIDORA_ADDR", "127.0.0.1:0")
			t.Setenv("SOPHIDORA_DATABASE_URL", storetest.URL(t))
			t.Setenv("SOPHIDORA_URL", "https://sophidora.example.com")
			t.Setenv(tt.variable, tt.value)
			err := run(t.Context(), func(string) { t.Error("it started") })
			if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "hidden") {
				t.Errorf("run = %v, want an error about %s without the secret", err, tt.want)
			}
		})
	}
}

func TestAddUser(t *testing.T) {
	t.Setenv("SOPHIDORA_DATABASE_URL", storetest.URL(t))
	add := func(password string, args ...string) error {
		file := filepath.Join(t.TempDir(), "password")
		if err := os.WriteFile(file, []byte(password+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		in, err := os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = in.Close() }()
		return addUser(t.Context(), args, in, io.Discard)
	}
	if err := add("a long password", "-email", "ada@example.com", "-name", "Ada", "-admin"); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, password, email, display, want string }{
		{"same email in capitals", "a long password", "ADA@example.com", "Ada", "another account"},
		{"short password", "short", "b@example.com", "B", "at least 12"},
		{"bad email", "a long password", "Ada <a@example.com>", "B", "email address"},
		{"no name", "a long password", "b@example.com", " ", "name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := add(tt.password, "-email", tt.email, "-name", tt.display)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("addUser = %v, want an error about %q", err, tt.want)
			}
		})
	}
}

func TestLockSomeoneOut(t *testing.T) {
	t.Setenv("SOPHIDORA_DATABASE_URL", storetest.URL(t))
	db, err := openStore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, u := range []auth.User{{Email: "ada@example.com", Name: "Ada", Administrator: true}, {Email: "mei@example.com", Name: "Mei"}} {
		if _, err := auth.AddUser(t.Context(), db, u, "a long password"); err != nil {
			t.Fatal(err)
		}
	}
	left := func() (text string) {
		t.Helper()
		err := db.QueryRow(t.Context(), `SELECT concat_ws(' ', active, (SELECT count(*) FROM sessions WHERE user_id = u.id), (SELECT count(*) FROM api_tokens WHERE user_id = u.id))
			FROM users u WHERE email = 'mei@example.com'`).Scan(&text)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	fill := func() {
		t.Helper()
		if _, err := db.Exec(t.Context(), `WITH a AS (INSERT INTO sessions (token_hash, user_id, expires_at) SELECT sha256('s'), id, now() + interval '1 day' FROM users WHERE email = 'mei@example.com')
			INSERT INTO api_tokens (user_id, name, token_hash) SELECT id, 'x', sha256('t') FROM users WHERE email = 'mei@example.com'`); err != nil {
			t.Fatal(err)
		}
	}
	fill()
	if err := setActive(t.Context(), "deactivate-user", []string{"-email", "MEI@example.com"}, io.Discard); err != nil || left() != "f 0 0" {
		t.Errorf("deactivated = %v, %s", err, left())
	}
	if err := setActive(t.Context(), "activate-user", []string{"-email", "mei@example.com"}, io.Discard); err != nil || left() != "t 0 0" {
		t.Errorf("activated = %v, %s", err, left())
	}
	for email, want := range map[string]string{"ada@example.com": "last active administrator", "kim@example.com": "no account"} {
		if err := setActive(t.Context(), "deactivate-user", []string{"-email", email}, io.Discard); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("deactivate %s = %v, want %q", email, err, want)
		}
	}
	fill()
	if tokens, err := auth.SetPassword(t.Context(), db, "mei@example.com", "another long one", false); err != nil || tokens != 1 || left() != "t 0 1" {
		t.Errorf("a new password = %d, %v, %s", tokens, err, left())
	}
	if _, err := auth.SetPassword(t.Context(), db, "mei@example.com", "another long one", true); err != nil || left() != "t 0 0" {
		t.Errorf("with -revoke-tokens = %v, %s", err, left())
	}
}

func smallExport(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "export.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	w, err := z.Create("entities.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, `<hibernate-generic><object class="Space"><id name="id">1</id><property name="key">BIKE</property></object></hibernate-generic>`); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(z.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckExport(t *testing.T) {
	t.Setenv("SOPHIDORA_DATABASE_URL", "")
	path := smallExport(t)
	var out strings.Builder
	if err := checkExport([]string{"-file", path}, &out); err != nil || !strings.Contains(out.String(), `0  pages in "BIKE" (BIKE)`) {
		t.Errorf("checkExport = %v, with\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Nothing was imported") {
		t.Error("it doesn't say that nothing was imported")
	}
	for want, args := range map[string][]string{"-file": nil, "zip file": {"-file", "main.go"}, "only the options": {path}} {
		if err := checkExport(args, io.Discard); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("checkExport(%q) = %v, want an error about %s", args, err, want)
		}
	}
}

func TestImport(t *testing.T) {
	t.Setenv("SOPHIDORA_DATABASE_URL", storetest.URL(t))
	path := smallExport(t)
	db, err := openStore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := auth.AddUser(t.Context(), db, auth.User{Email: "ada@example.com", Name: "Ada"}, ""); err != nil {
		t.Fatal(err)
	}
	for want, args := range map[string][]string{
		"-owner":            {"-file", path},
		"-file":             {"-owner", "ada@example.com"},
		"no active account": {"-file", path, "-owner", "x@example.com"},
		"-versions":         {"-file", path, "-owner", "ada@example.com", "-versions", "-1"},
	} {
		if err := importExport(t.Context(), args, io.Discard); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("importExport(%q) = %v, want an error about %s", args, err, want)
		}
	}
	for _, want := range []string{"0 pages with 0 versions, 0 files and 0 comments were imported", "was imported before"} {
		var out strings.Builder
		if err := importExport(t.Context(), []string{"-file", path, "-owner", "Ada@example.com"}, &out); err != nil || !strings.Contains(out.String(), want) {
			t.Errorf("importExport = %v, want %q in\n%s", err, want, out.String())
		}
	}
}
