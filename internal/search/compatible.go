package search

import (
	"fmt"
	"html"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

// mostCompatible is how many results one answer of the compatible search has,
// however many were asked for. The documentation allows it.
const mostCompatible = 100

// expandable are the details that are always there, so asking for them is fine.
var expandable = []string{"content", "content.space", "content.version", "space", "version"}

// compatible answers a search like version 1 of Confluence's API.
func (s *Service) compatible(w http.ResponseWriter, r *http.Request, u auth.User) error {
	began := time.Now()
	q := httpapi.ReadQuery(r)
	cql := q.Text("cql")
	if !q.Has("cql") {
		q.Wrong("cql", "Say what to look for.")
	}
	limit := min(q.Int("limit", 25, 0, 1<<31-1), mostCompatible)
	offset, after := int64(q.Int("start", 0, 0, 1<<31-1)), q.Cursor("cql")
	if after != nil {
		if offset = after.ID; offset < 0 {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
	}
	also, only := q.Bool("includeArchivedSpaces"), q.Bool("excludeCurrentSpaces")
	strategy := q.OneOf("excerpt", "highlight", "indexed", "none", "highlight_unescaped", "indexed_unescaped")
	for _, name := range q.List("expand", 20) {
		if name != "" && !slices.Contains(expandable, name) {
			q.Wrong("expand", "Only content.space and content.version are supported, and they are always there.")
		}
	}
	_ = q.Bool("next") // the cursor says it
	q.Refuse("prev", "Only the next part can be asked for.")
	if err := q.Err(); err != nil {
		return err
	}
	a, err := s.ask(u, cql, false)
	if err != nil {
		return err
	}
	switch {
	case only:
		a.where += " AND s.status = 'archived'"
	case !also:
		a.where += " AND s.status = 'current'"
	}
	var total int
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+a.where, a.args...).Scan(&total); err != nil {
		return err
	}
	score, sort := a.order(true)
	wanted := a.wanted
	if strings.HasPrefix(strategy, "indexed") {
		wanted = nil // the beginning of the text
	}
	rows, err := s.DB.Query(r.Context(), "SELECT s.key, s.status, coalesce(a.version, p.version), coalesce(f.comment, v.message), a.id IS NOT NULL, "+score+"::real, "+
		columns+a.where+" ORDER BY "+sort+" LIMIT "+a.arg(limit+1)+" OFFSET "+a.arg(offset), a.args...)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]api.RestSearchResult{}, rows, func(row pgx.CollectableRow) (out api.RestSearchResult, err error) {
		var key, status, message string
		var number int
		var isFile bool
		var rank float32
		found, err := read(row, wanted, &key, &status, &number, &message, &isFile, &rank)
		if err != nil {
			return out, err
		}
		page, space := "/pages/"+found.PageId, "/spaces/"+key
		out = api.RestSearchResult{
			Content: api.RestContent{
				Id: found.Id, Type: string(found.Type), Status: "current", Title: found.Title,
				Space:           &api.RestSpace{Key: key, Name: found.SpaceName, Type: "global", Status: status, UnderscoreLinks: api.RestLinks{Webui: &space}},
				Version:         &api.RestVersion{Number: number, When: found.ModifiedAt, Message: &message},
				UnderscoreLinks: api.RestLinks{Webui: &page},
			},
			Title: found.Title, Url: page, Breadcrumbs: []map[string]any{}, EntityType: "content",
			ResultGlobalContainer: api.RestContainer{Title: found.SpaceName, DisplayUrl: space},
			LastModified:          found.ModifiedAt, FriendlyLastModified: found.ModifiedAt.UTC().Format("Jan 02, 2006"), Score: rank,
		}
		if isFile {
			download := fmt.Sprintf("%s/attachments/%s/download", auth.Path, found.Id)
			out.Content.UnderscoreLinks.Download = &download
			out.ResultParentContainer = &api.RestContainer{Title: found.PageTitle, DisplayUrl: page}
		}
		if strategy != "none" {
			for _, piece := range found.Excerpt {
				out.Excerpt += piece.Text
			}
			if !strings.HasSuffix(strategy, "_unescaped") {
				out.Excerpt = html.EscapeString(out.Excerpt)
			}
		}
		return out, nil
	})
	if err != nil {
		return err
	}
	base, none := s.Origin(r), ""
	links := api.RestLinks{Base: &base, Context: &none}
	if len(results) > limit {
		results = results[:limit]
		if limit > 0 {
			next := q.Next(w, r, httpapi.Cursor{Sort: "cql", ID: offset + int64(limit)})
			links.Next = &next
		}
	}
	httpapi.JSON(w, http.StatusOK, api.RestSearch{
		Results: results, Start: int(offset), Limit: limit, Size: len(results), TotalSize: total, CqlQuery: cql,
		SearchDuration: int(time.Since(began).Milliseconds()), UnderscoreLinks: links,
	})
	return nil
}
