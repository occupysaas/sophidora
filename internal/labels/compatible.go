package labels

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

// The labels in Confluence's API. Version 2 reads them, and version 1 changes them.
// Ours all have the prefix that its public labels have.
const global = "global"

func (s *Service) ofPage(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	prefix := q.OneOf("prefix", "my", "team", global, "system")
	return s.compatible(w, r, u, q, &id, nil, prefix == "" || prefix == global)
}

func (s *Service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	ids := q.IDs("label-id", 250)
	prefixes := q.Several("prefix", "my", "team", global, "system")
	return s.compatible(w, r, u, q, nil, ids, prefixes == nil || slices.Contains(prefixes, global))
}

// compatible lists the labels of a page, or those of all current pages.
func (s *Service) compatible(w http.ResponseWriter, r *http.Request, u auth.User, q *httpapi.Query, page *int64, ids []int64, any bool) error {
	sort := q.OneOf("sort", "name", "-name")
	if sort == "" {
		sort = "name"
	}
	limit, after := q.Int("limit", 25, 1, 250), q.Cursor(sort)
	if err := q.Err(); err != nil {
		return err
	}
	if page != nil {
		if err := pages.CanSee(r.Context(), s.DB, u.ID, *page); err != nil {
			return err
		}
	}
	compare, way := ">", "ASC"
	if sort == "-name" {
		compare, way = "<", "DESC"
	}
	start := ""
	if after != nil {
		start = after.Value
	}
	rows, err := s.DB.Query(r.Context(), `SELECT DISTINCT l.id::text, l.name FROM page_labels l JOIN pages p ON p.id = l.page_id
		WHERE`+access.VisiblePage+` AND $2 AND (l.page_id = $3 OR $3::bigint IS NULL AND p.status = 'current') AND ($4::bigint[] IS NULL OR l.id = ANY($4))
		AND (NOT $5 OR l.name `+compare+" $6) ORDER BY l.name "+way+" LIMIT $7", u.ID, any, page, ids, after != nil, start, limit+1)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]api.ContentLabel{}, rows, func(row pgx.CollectableRow) (api.ContentLabel, error) {
		l := api.ContentLabel{Prefix: global}
		return l, row.Scan(&l.Id, &l.Name)
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	if len(results) > limit {
		results = results[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: sort, Value: results[limit-1].Name})
		links.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, api.ContentLabels{Results: results, UnderscoreLinks: links})
	return nil
}

func (s *Service) restList(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	prefix := q.OneOf("prefix", "my", "team", global, "system")
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	}
	results := []api.RestLabel{}
	if prefix == "" || prefix == global {
		rows, err := s.DB.Query(r.Context(), "SELECT id::text, name FROM page_labels WHERE page_id = $1 ORDER BY name LIMIT $2 OFFSET $3", id, limit+1, start)
		if err != nil {
			return err
		}
		results, err = pgx.AppendRows(results, rows, func(row pgx.CollectableRow) (api.RestLabel, error) {
			l := api.RestLabel{Prefix: global}
			err := row.Scan(&l.Id, &l.Name)
			l.Label = l.Name
			return l, err
		})
		if err != nil {
			return err
		}
	}
	base, none := s.Origin(r), ""
	links := api.RestLinks{Base: &base, Context: &none}
	if len(results) > limit {
		results = results[:limit]
		values := url.Values{}
		if prefix != "" {
			values.Set("prefix", prefix)
		}
		values.Set("start", strconv.Itoa(start+limit))
		values.Set("limit", strconv.Itoa(limit))
		next := fmt.Sprintf("/wiki/rest/api/content/%d/label?%s", id, values.Encode())
		links.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, api.RestLabels{Results: results, Start: start, Limit: limit, Size: len(results), UnderscoreLinks: links})
	return nil
}

func (s *Service) add(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	// One label, or a list of them.
	body, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(body, []byte("[")) {
		body = slices.Concat([]byte("["), body, []byte("]"))
	}
	var sent []api.RestLabelCreate
	if json.Unmarshal(body, &sent) != nil || len(sent) == 0 || len(sent) > maxOnPage {
		return httpapi.Fail(http.StatusBadRequest, "Send 1 to 100 labels, each with a prefix and a name.")
	}
	var names []string
	for i, l := range sent {
		name, ok := Clean(l.Name)
		if !ok {
			return httpapi.Invalid(map[string]string{fmt.Sprintf("%d.name", i): errName})
		}
		if l.Prefix != global {
			return httpapi.Invalid(map[string]string{fmt.Sprintf("%d.prefix", i): "Only global labels are supported here."})
		}
		names = append(names, name)
	}
	if _, err := s.apply(r.Context(), u.ID, id, names, nil); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, name FROM page_labels WHERE page_id = $1 ORDER BY name", id)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]api.RestLabel{}, rows, func(row pgx.CollectableRow) (api.RestLabel, error) {
		l := api.RestLabel{Prefix: global}
		err := row.Scan(&l.Id, &l.Name)
		l.Label = l.Name
		return l, err
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	httpapi.JSON(w, http.StatusOK, api.RestLabels{Results: results, Limit: max(maxOnPage, len(results)), Size: len(results), UnderscoreLinks: api.RestLinks{Base: &base}})
	return nil
}

// remove takes the label from the path or, for one with a slash, from a parameter.
func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q, name := httpapi.ReadQuery(r), r.PathValue("label")
	if name == "" {
		name = q.Text("name")
	}
	name, ok := Clean(name)
	if !ok {
		q.Wrong("name", errName)
	}
	if err := q.Err(); err != nil {
		return err
	}
	if _, err := s.apply(r.Context(), u.ID, id, nil, []string{name}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
