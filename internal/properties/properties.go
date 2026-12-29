// Package properties keeps what programs remember about pages and files.
package properties

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/attachments"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

const (
	maxKey     = 255      // characters
	maxValue   = 64 << 10 // bytes
	maxMessage = 1000     // characters
	most       = 100      // of one page or file
)

// Service answers the operations on properties. Whoever sees a page sees them.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/properties", accounts.Require(s.ofPage(s.list)))
	mux.HandleFunc("POST /wiki/api/v2/pages/{id}/properties", accounts.Require(s.ofPage(s.create)))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/properties/{property}", accounts.Require(s.ofPage(s.get)))
	mux.HandleFunc("PUT /wiki/api/v2/pages/{id}/properties/{property}", accounts.Require(s.ofPage(s.update)))
	mux.HandleFunc("DELETE /wiki/api/v2/pages/{id}/properties/{property}", accounts.Require(s.ofPage(s.delete)))
	mux.HandleFunc("GET /wiki/api/v2/attachments/{id}/properties", accounts.Require(s.ofFile(s.list)))
	mux.HandleFunc("POST /wiki/api/v2/attachments/{id}/properties", accounts.Require(s.ofFile(s.create)))
	mux.HandleFunc("GET /wiki/api/v2/attachments/{id}/properties/{property}", accounts.Require(s.ofFile(s.get)))
	mux.HandleFunc("PUT /wiki/api/v2/attachments/{id}/properties/{property}", accounts.Require(s.ofFile(s.update)))
	mux.HandleFunc("DELETE /wiki/api/v2/attachments/{id}/properties/{property}", accounts.Require(s.ofFile(s.delete)))
}

// place is what the properties belong to: a page, or a file on it.
type place struct {
	page int64
	file *int64
}

// here is the condition for it, whose arguments are the first two.
const here = " page_id = $1 AND attachment_id IS NOT DISTINCT FROM $2::bigint "

type handler func(http.ResponseWriter, *http.Request, auth.User, place) error

// ofPage and ofFile find the place in the path, which the person must be able to see.
func (s *Service) ofPage(next handler) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := httpapi.PathID(r)
		if err != nil {
			return err
		}
		if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
			return err
		}
		return next(w, r, u, place{page: id})
	}
}

func (s *Service) ofFile(next handler) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		id, err := attachments.PathID(r, "id")
		if err != nil {
			return err
		}
		page, err := attachments.PageOf(r.Context(), s.DB, u.ID, id)
		if err != nil {
			return err
		}
		return next(w, r, u, place{page, &id})
	}
}

var errMissing = httpapi.Fail(http.StatusNotFound, "There is no such property.")

const columns = " id::text, key, value::text, version, replace(author_id::text, '-', ''), created_at, message "

func scan(row pgx.Row) (p api.ContentProperty, err error) {
	var value string
	err = row.Scan(&p.Id, &p.Key, &value, &p.Version.Number, &p.Version.AuthorId, &p.Version.CreatedAt, &p.Version.Message)
	p.Value = json.RawMessage(value)
	if errors.Is(err, pgx.ErrNoRows) {
		err = errMissing
	}
	return p, err
}

// number reads the property in the path.
func number(r *http.Request) (int64, error) {
	id, ok := httpapi.ParseID(r.PathValue("property"))
	if !ok {
		return 0, httpapi.Invalid(map[string]string{"property": "It must be a number."})
	}
	return id, nil
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, _ auth.User, at place) error {
	q := httpapi.ReadQuery(r)
	var key *string
	if q.Has("key") {
		k := q.Text("key")
		key = &k
	}
	sort := q.OneOf("sort", "key", "-key")
	if sort == "" {
		sort = "key"
	}
	limit, after := q.Int("limit", 25, 1, 250), q.Cursor(sort)
	if err := q.Err(); err != nil {
		return err
	}
	compare, way := ">", "ASC"
	if sort == "-key" {
		compare, way = "<", "DESC"
	}
	start := ""
	if after != nil {
		start = after.Value
	}
	rows, err := s.DB.Query(r.Context(), "SELECT"+columns+`FROM page_properties WHERE`+here+`AND ($3::text IS NULL OR key = $3)
		AND (NOT $4 OR key COLLATE "C" `+compare+` $5) ORDER BY key COLLATE "C" `+way+" LIMIT $6", at.page, at.file, key, after != nil, start, limit+1)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]api.ContentProperty{}, rows, func(row pgx.CollectableRow) (api.ContentProperty, error) { return scan(row) })
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	if len(results) > limit {
		results = results[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: sort, Value: results[limit-1].Key})
		links.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, api.ContentProperties{Results: results, UnderscoreLinks: links})
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, _ auth.User, at place) error {
	id, err := number(r)
	if err != nil {
		return err
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	p, err := scan(s.DB.QueryRow(r.Context(), "SELECT"+columns+"FROM page_properties WHERE"+here+"AND id = $3", at.page, at.file, id))
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, p)
	return nil
}

func check(value json.RawMessage, problems map[string]string) {
	switch {
	case value == nil:
		problems["value"] = "Send a value."
	case len(value) > maxValue:
		problems["value"] = "It can have at most 64 KiB."
	case !utf8.Valid(value):
		problems["value"] = "It must be UTF-8."
	}
}

// change does something to the page's properties, for someone who may edit it. The
// page stays locked, so that two programs can't do it at once.
func (s *Service) change(r *http.Request, u auth.User, page int64, do func(pgx.Tx) error) error {
	return pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if _, err := pages.MayChange(r.Context(), tx, u.ID, page, access.Edit); err != nil {
			return err
		}
		return do(tx)
	})
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User, at place) error {
	body, err := httpapi.ReadKnown[api.ContentPropertyCreate](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if strings.TrimSpace(body.Key) == "" || utf8.RuneCountInString(body.Key) > maxKey {
		problems["key"] = "It needs 1 to 255 characters."
	}
	check(body.Value, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	var made api.ContentProperty
	err = s.change(r, u, at.page, func(tx pgx.Tx) error {
		var taken bool
		var count int
		if err := tx.QueryRow(r.Context(), "SELECT coalesce(bool_or(key = $3), false), count(*) FROM page_properties WHERE"+here, at.page, at.file, body.Key).Scan(&taken, &count); err != nil {
			return err
		}
		if taken {
			return httpapi.Invalid(map[string]string{"key": "There is a property with this key."})
		}
		if count >= most {
			return httpapi.Invalid(map[string]string{"key": "There can be at most 100 properties."})
		}
		made, err = scan(tx.QueryRow(r.Context(), "INSERT INTO page_properties (page_id, attachment_id, key, value, author_id) VALUES ($1, $2, $3, $4::text::json, $5) RETURNING"+columns, at.page, at.file, body.Key, string(body.Value), u.ID))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, made)
	return nil
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User, at place) error {
	id, err := number(r)
	if err != nil {
		return err
	}
	body, err := httpapi.ReadKnown[api.ContentPropertyUpdate](w, r)
	if err != nil {
		return err
	}
	problems, message := map[string]string{}, ""
	check(body.Value, problems)
	if body.Version.CreatedAt != nil || body.Version.AuthorId != nil {
		problems["version"] = "The server sets createdAt and authorId."
	}
	if body.Version.Message != nil {
		message = *body.Version.Message
	}
	if utf8.RuneCountInString(message) > maxMessage {
		problems["version"] = "The message can have at most 1000 characters."
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	var now api.ContentProperty
	err = s.change(r, u, at.page, func(tx pgx.Tx) error {
		before, err := scan(tx.QueryRow(r.Context(), "SELECT"+columns+"FROM page_properties WHERE"+here+"AND id = $3", at.page, at.file, id))
		if err != nil {
			return err
		}
		if before.Key != body.Key {
			return httpapi.Invalid(map[string]string{"key": "The key of a property can't change."})
		}
		if body.Version.Number != before.Version.Number+1 {
			return httpapi.Fail(http.StatusConflict, "The number of the version must be one more than the newest one.")
		}
		now, err = scan(tx.QueryRow(r.Context(), "UPDATE page_properties SET value = $2::text::json, version = version + 1, message = $3, author_id = $4, created_at = now() WHERE id = $1 RETURNING"+columns, id, string(body.Value), message, u.ID))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, now)
	return nil
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, u auth.User, at place) error {
	id, err := number(r)
	if err != nil {
		return err
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	err = s.change(r, u, at.page, func(tx pgx.Tx) error {
		done, err := tx.Exec(r.Context(), "DELETE FROM page_properties WHERE"+here+"AND id = $3", at.page, at.file, id)
		if err == nil && done.RowsAffected() == 0 {
			return errMissing
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
