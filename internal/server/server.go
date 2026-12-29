// Package server is Sophidora's HTTP surface: the health check, the API and the
// web app.
package server

import (
	"io/fs"
	"net/http"
	"net/netip"
	"path"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/attachments"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/comments"
	compatserver "github.com/occupysaas/sophidora/internal/compat/server"
	"github.com/occupysaas/sophidora/internal/confluence"
	"github.com/occupysaas/sophidora/internal/gidora"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/labels"
	"github.com/occupysaas/sophidora/internal/links"
	"github.com/occupysaas/sophidora/internal/notifications"
	"github.com/occupysaas/sophidora/internal/pages"
	"github.com/occupysaas/sophidora/internal/properties"
	"github.com/occupysaas/sophidora/internal/search"
	"github.com/occupysaas/sophidora/internal/spaces"
	"github.com/occupysaas/sophidora/internal/templates"
)

// Config is what the server needs.
type Config struct {
	// App holds the built web app, with index.html at its root.
	App fs.FS
	DB  *pgxpool.Pool
	// Files keeps the files on pages. Without it, they can have up to 25 MiB and
	// stay in the database.
	Files *attachments.Service
	// URL is the site's public address without a final slash. If it's empty,
	// links use the address of each request.
	URL    string
	OIDC   auth.OIDCConfig
	Gidora gidora.Config
	// Imports says where exports are.
	Imports confluence.Service
	// Email says whether email is set up.
	Email bool
	// Proxies are the networks of proxies whose X-Forwarded-For is true.
	Proxies []netip.Prefix
}

// New returns the handler for the whole site.
func New(c Config) (http.Handler, error) {
	// Browsers send the session cookie by themselves, so another site must not
	// be able to make them change anything here.
	crossOrigin := http.NewCrossOriginProtection()
	if c.URL != "" {
		if err := crossOrigin.AddTrustedOrigin(c.URL); err != nil {
			return nil, err
		}
	}
	crossOrigin.SetDenyHandler(httpapi.Handle(func(http.ResponseWriter, *http.Request) error {
		return httpapi.Fail(http.StatusForbidden, "Requests from another site are not allowed.")
	}))
	mux, err := routes(c)
	if err != nil {
		return nil, err
	}
	return secureHeaders(inTime(crossOrigin.Handler(withoutSlash(mux)), grace), strings.HasPrefix(c.URL, "https://")), nil
}

// withoutSlash takes a final slash off the paths of Confluence's API. Some programs
// send one, and a redirect would lose the body of a request.
func withoutSlash(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// An encoded slash at the end belongs to a name, such as a label's.
		if path, found := strings.CutSuffix(r.URL.Path, "/"); found && strings.HasPrefix(path, "/wiki/") && strings.HasSuffix(r.URL.EscapedPath(), "/") {
			// The two forms of the address must stay the same.
			changed := *r.URL
			changed.Path, changed.RawPath = path, strings.TrimSuffix(r.URL.RawPath, "/")
			r = r.WithContext(r.Context())
			r.URL = &changed
		}
		next.ServeHTTP(w, r)
	})
}

func routes(c Config) (*http.ServeMux, error) {
	mux := http.NewServeMux()
	// Also asks the database, so that a proxy sends nobody to a server without one.
	mux.HandleFunc("GET /healthz", httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		if err := c.DB.Ping(r.Context()); err != nil {
			return httpapi.Fail(http.StatusServiceUnavailable, "The database can't be reached.")
		}
		httpapi.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return nil
	}))
	accounts := &auth.Service{DB: c.DB, Proxies: c.Proxies, Origin: func(r *http.Request) string {
		if c.URL != "" {
			return c.URL
		}
		return "http://" + r.Host
	}}
	accounts.Routes(mux)
	accounts.PeopleRoutes(mux)
	(&access.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&spaces.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&pages.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&comments.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&notifications.Service{DB: c.DB, Origin: accounts.Origin, Email: c.Email}).Routes(mux, accounts)
	(&labels.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&properties.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&templates.Service{DB: c.DB}).Routes(mux, accounts)
	(&links.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&search.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	(&compatserver.Service{DB: c.DB, Origin: accounts.Origin}).Routes(mux, accounts)
	c.Imports.DB, c.Imports.Origin = c.DB, accounts.Origin
	c.Imports.Routes(mux, accounts)
	files := c.Files
	if files == nil {
		files = &attachments.Service{DB: c.DB, Limit: 25 << 20}
	}
	files.Origin, accounts.FileLimit = accounts.Origin, files.Limit
	files.Routes(mux, accounts)
	if err := accounts.OIDCRoutes(mux, c.URL, c.OIDC); err != nil {
		return nil, err
	}
	if err := (&gidora.Service{DB: c.DB, Config: c.Gidora, Origin: c.URL}).Routes(mux, accounts); err != nil {
		return nil, err
	}
	// API paths never fall back to the web app: a program that asks for a
	// missing operation must not get a page with status 200.
	// Programs written for Confluence call the paths under /wiki.
	missing := httpapi.Handle(func(http.ResponseWriter, *http.Request) error {
		return httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
	})
	for _, prefix := range []string{"/api/", "/wiki/api/", "/wiki/rest/"} {
		mux.HandleFunc(prefix, missing)
	}
	mux.Handle("/", webApp(c.App))
	return mux, nil
}

// webApp serves the built files. Any other path gets index.html, because the
// web app does its own routing.
func webApp(app fs.FS) http.Handler {
	files := http.FileServerFS(app)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(app, name); err == nil && !info.IsDir() && name != "index.html" {
			if strings.HasPrefix(name, "assets/") {
				// Vite puts a content hash in these names.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		index, err := fs.ReadFile(app, "index.html")
		if err != nil {
			http.Error(w, "The web app has not been built. Run `npm run build` in web/ and build the server again.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

// secureHeaders limits what a page can load and who can use it. https is for a
// site with such an address: browsers then never go there without it.
func secureHeaders(next http.Handler, https bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
		if https {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}
