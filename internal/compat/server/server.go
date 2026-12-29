// Package server implements the self-hosted Confluence REST API (version 1,
// under /wiki/rest/api) as a thin adapter over Sophidora's spaces, pages,
// attachments, labels, and access packages.
package server

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

const (
	maxBody     = 20 << 20
	maxInAnswer = 20 << 20
)

// Service answers the self-hosted Confluence REST API operations.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

// Routes adds the self-hosted Confluence REST API routes under /wiki/rest/api.
// Existing version 1 routes for user/current, search, labels, and files live in
// their own packages and are extended there.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET /wiki/rest/api/space", accounts.Require(s.listSpaces))
	mux.HandleFunc("POST /wiki/rest/api/space", accounts.Require(s.createSpace))
	mux.HandleFunc("GET /wiki/rest/api/space/{spaceKey}", accounts.Require(s.getSpace))
	mux.HandleFunc("GET /wiki/rest/api/space/{spaceKey}/content", accounts.Require(s.getSpaceContent))

	mux.HandleFunc("GET /wiki/rest/api/content", accounts.Require(s.listContent))
	mux.HandleFunc("POST /wiki/rest/api/content", accounts.Require(s.createContent))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}", accounts.Require(s.getContent))
	mux.HandleFunc("PUT /wiki/rest/api/content/{id}", accounts.Require(s.updateContent))
	mux.HandleFunc("DELETE /wiki/rest/api/content/{id}", accounts.Require(s.deleteContent))

	mux.HandleFunc("GET /wiki/rest/api/content/{id}/child/page", accounts.Require(s.listChildren))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/history", accounts.Require(s.getHistory))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/version", accounts.Require(s.listVersions))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/restriction", accounts.Require(s.listRestrictions))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/restriction/byOperation", accounts.Require(s.getRestrictionsByOp))
}

var (
	errMissingSpace   = httpapi.Fail(http.StatusNotFound, "The space was not found.")
	errMissingPage    = httpapi.Fail(http.StatusNotFound, "The page was not found.")
	errMissingVersion = httpapi.Fail(http.StatusNotFound, "The page has no such version.")
)

func text(id int64) string { return strconv.FormatInt(id, 10) }

// parseExpand validates and returns the requested expand keys.
func parseExpand(q *httpapi.Query, allowed []string) map[string]bool {
	out := map[string]bool{}
	for _, raw := range q.List("expand", 40) {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if !slices.Contains(allowed, key) {
			q.Wrong("expand", "Unsupported expand value: "+key+".")
			continue
		}
		out[key] = true
	}
	return out
}

func hasAny(m map[string]bool, keys ...string) bool {
	for _, k := range keys {
		if m[k] {
			return true
		}
	}
	return false
}

func (s *Service) listLinks(r *http.Request, selfPath string, next *string) api.RestLinks {
	base, none := s.Origin(r), ""
	self := base + selfPath
	return api.RestLinks{Base: &base, Context: &none, Self: &self, Next: next}
}

func nextOffset(r *http.Request, start, limit int) string {
	values, _ := url.ParseQuery(r.URL.RawQuery)
	values.Set("start", strconv.Itoa(start+limit))
	values.Set("limit", strconv.Itoa(limit))
	return fmt.Sprintf("%s?%s", r.URL.EscapedPath(), values.Encode())
}

// restUser builds a RestUser, hiding another person's email address unless the
// caller is an administrator (Decision 14).
func restUser(id, name, email string, viewer auth.User) api.RestUser {
	shown := ""
	if viewer.Administrator || id == viewer.ID {
		shown = email
	}
	return api.RestUser{
		Type:        "known",
		AccountId:   id,
		AccountType: "atlassian",
		Email:       shown,
		PublicName:  name,
		DisplayName: name,
	}
}
