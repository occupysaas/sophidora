// Package labels keeps the labels of pages.
package labels

import (
	"context"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

const (
	// maxName is in characters.
	maxName = 255
	// maxOnPage is how many labels a page can have.
	maxOnPage = 100
)

const errName = "A label has up to 255 characters, without spaces, commas and colons."

// Service adds labels to pages and lists them.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/labels", accounts.Require(s.list))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/labels", accounts.Require(s.change))
	mux.HandleFunc("GET /wiki/api/v2/labels", accounts.Require(s.all))
	mux.HandleFunc("GET /wiki/api/v2/pages/{id}/labels", accounts.Require(s.ofPage))
	mux.HandleFunc("GET /wiki/rest/api/content/{id}/label", accounts.Require(s.restList))
	mux.HandleFunc("POST /wiki/rest/api/content/{id}/label", accounts.Require(s.add))
	mux.HandleFunc("DELETE /wiki/rest/api/content/{id}/label", accounts.Require(s.remove))
	mux.HandleFunc("DELETE /wiki/rest/api/content/{id}/label/{label}", accounts.Require(s.remove))
}

// refused are characters that separate labels, or a label from its kind.
func refused(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || r == ',' || r == ':'
}

// Clean returns a label as it is kept, in lower case. It isn't ok if it can't be one.
func Clean(name string) (_ string, ok bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	return name, name != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= maxName && !strings.ContainsFunc(name, refused)
}

// Fit is Clean for a label from elsewhere. It puts a hyphen where a character can't be.
func Fit(name string) (string, bool) {
	return Clean(strings.Map(func(r rune) rune {
		if refused(r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(name)))
}

func (s *Service) change(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	body, err := httpapi.Read[api.LabelChange](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	clean := func(field string, names *[]string) []string {
		all := []string{}
		if names == nil {
			return all
		}
		if len(*names) > maxOnPage {
			problems[field] = "It can have at most 100 labels."
			return all
		}
		for _, name := range *names {
			name, ok := Clean(name)
			if !ok {
				problems[field] = errName
			}
			all = append(all, name)
		}
		return all
	}
	add, remove := clean("add", body.Add), clean("remove", body.Remove)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	now, err := s.apply(r.Context(), u.ID, id, add, remove)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.PageLabels{Labels: now})
	return nil
}

// apply changes the labels of a page and returns those it has now.
func (s *Service) apply(ctx context.Context, person string, id int64, add, remove []string) (now []string, err error) {
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// The page stays locked, so that two changes can't add too many together.
		if _, err := pages.MayChange(ctx, tx, person, id, access.Edit); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM page_labels WHERE page_id = $1 AND name = ANY($2)", id, remove); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO page_labels (page_id, name) SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING", id, add); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT name FROM page_labels WHERE page_id = $1 ORDER BY name", id)
		if err != nil {
			return err
		}
		if now, err = pgx.AppendRows([]string{}, rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if len(now) > maxOnPage && len(add) > 0 {
			return httpapi.Invalid(map[string]string{"add": "A page can have at most 100 labels."})
		}
		return nil
	})
	return now, err
}

// list has the labels of the pages that the person can see. Those in the trash
// or the archive don't count.
func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	query := strings.ToLower(strings.TrimSpace(q.Text("query")))
	if utf8.RuneCountInString(query) > maxName {
		q.Wrong("query", "It can have at most 255 characters.")
	}
	var space *int64
	if ids := q.IDs("spaceId", 1); len(ids) > 0 {
		space = &ids[0]
	}
	limit, after := q.Int("limit", 25, 1, 100), q.Cursor("name")
	if err := q.Err(); err != nil {
		return err
	}
	start := ""
	if after != nil {
		start = after.Value
	}
	rows, err := s.DB.Query(r.Context(), `SELECT l.name, count(*) FROM page_labels l JOIN pages p ON p.id = l.page_id
		WHERE`+access.VisiblePage+` AND p.status = 'current' AND ($2::bigint IS NULL OR p.space_id = $2) AND strpos(l.name, $3) > 0 AND l.name > $4
		GROUP BY l.name ORDER BY l.name LIMIT $5`, u.ID, space, query, start, limit+1)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]api.Label{}, rows, func(row pgx.CollectableRow) (l api.Label, err error) {
		return l, row.Scan(&l.Name, &l.Pages)
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	if len(results) > limit {
		results = results[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: "name", Value: results[limit-1].Name})
		links.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, api.LabelList{Results: results, UnderscoreLinks: links})
	return nil
}
