// Package links knows where the links between pages lead, also after the pages
// got other titles.
package links

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// name is how a page names another.
type name struct{ space, title string }

// byID is the space of a link that has the page's address instead of its title.
// No space has this key.
const byID = "#"

func spaceKey(ctx context.Context, db querier, page int64) (key string, err error) {
	err = db.QueryRow(ctx, "SELECT s.key FROM pages p JOIN spaces s ON s.id = p.space_id WHERE p.id = $1", page).Scan(&key)
	return key, err
}

func nameOf(l storageformat.Link, own string) (n name, ok bool) {
	switch {
	case l.PageID != "":
		return name{byID, l.PageID}, true
	case l.Title == "" || strings.ContainsRune(l.Title+l.Space, 0):
		return n, false
	case l.Space == "":
		return name{own, l.Title}, true
	}
	return name{l.Space, l.Title}, true
}

// Index remembers where the links in the newest version of a page lead. A title
// is that of the page which has it now, or else the one that it led to before.
// It does nothing if it has read this version already.
func Index(ctx context.Context, tx querier, page int64) error {
	var version int
	var document []byte
	err := tx.QueryRow(ctx, `SELECT v.number, v.document::text FROM pages p JOIN page_versions v ON v.page_id = p.id AND v.number = p.version
		WHERE p.id = $1 AND NOT EXISTS (SELECT FROM page_links l WHERE l.page_id = p.id AND l.version = p.version)`, page).Scan(&version, &document)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	doc := new(storageformat.Node)
	if err := json.Unmarshal(document, doc); err != nil {
		return err
	}
	own, err := spaceKey(ctx, tx, page)
	if err != nil {
		return err
	}
	seen := map[name]bool{}
	spaces, titles := []string{}, []string{}
	for l := range storageformat.Links(doc) {
		if n, ok := nameOf(l, own); ok && !seen[n] && len(n.title) <= 1020 && len(n.space) <= 255 {
			seen[n] = true
			spaces, titles = append(spaces, n.space), append(titles, n.title)
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO page_links AS l (page_id, space_key, title, target_id, version)
		SELECT $1, k.space, k.title, coalesce(p.id, same.id), $2 FROM unnest($3::text[], $4::text[]) k(space, title)
			LEFT JOIN spaces s ON s.key = k.space LEFT JOIN pages p ON p.space_id = s.id AND p.title = k.title AND p.status = 'current'
			LEFT JOIN pages same ON same.id = CASE k.space WHEN '`+byID+`' THEN k.title::bigint END
		ON CONFLICT (page_id, space_key, title) DO UPDATE SET target_id = coalesce(excluded.target_id, l.target_id), version = excluded.version`, page, version, spaces, titles)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "DELETE FROM page_links WHERE page_id = $1 AND version <> $2", page, version)
	return err
}

// Same is Index for a new version with the text of the one before.
func Same(ctx context.Context, tx querier, page int64) error {
	_, err := tx.Exec(ctx, "UPDATE page_links l SET version = p.version FROM pages p WHERE p.id = $1 AND l.page_id = p.id AND l.version = p.version - 1", page)
	return err
}

// Copy is Index for a new page with the text of another.
func Copy(ctx context.Context, tx querier, from, to int64) error {
	_, err := tx.Exec(ctx, "INSERT INTO page_links (page_id, space_key, title, target_id, version) SELECT $2, space_key, title, target_id, 1 FROM page_links WHERE page_id = $1", from, to)
	return err
}

// Clean takes away what Fill added, which nobody has to believe.
func Clean(doc *storageformat.Node) {
	if doc == nil {
		return
	}
	for l := range storageformat.Links(doc) {
		l.Forget()
	}
}

var accountID = regexp.MustCompile(`^[0-9a-f]{8}-?([0-9a-f]{4}-?){3}[0-9a-f]{12}$`)

// Fill gives the links in a stored document the titles that their pages have now,
// and says where they lead. The document belongs to page, or to none if it is 0,
// and person reads it.
// What they can't see stays as it is, just like what isn't there.
//
// A title leads to the page that the published text led to, else to the one that
// has it now, else to the last that had it. Comments, drafts and old versions
// have only the last two.
func Fill(ctx context.Context, db querier, person string, page int64, document []byte) ([]byte, error) {
	if !storageformat.MayHaveLinks(document) {
		return document, nil
	}
	doc := new(storageformat.Node)
	if err := json.Unmarshal(document, doc); err != nil {
		return nil, err
	}
	own := ""
	if page != 0 {
		var err error
		if own, err = spaceKey(ctx, db, page); err != nil {
			return nil, err
		}
	}
	to := map[name][]storageformat.Link{}
	people := map[string][]storageformat.Link{}
	spaces, titles, accounts, keys := []string{}, []string{}, []string{}, []string{}
	for l := range storageformat.Links(doc) {
		l.Forget()
		switch {
		case l.PageID != "":
			// It has the address already.
		case accountID.MatchString(l.Account):
			id := strings.ReplaceAll(l.Account, "-", "")
			people[id] = append(people[id], l)
			accounts = append(accounts, id)
		case l.UserKey != "" && !strings.ContainsRune(l.UserKey, 0):
			people["key "+l.UserKey] = append(people["key "+l.UserKey], l)
			keys = append(keys, l.UserKey)
		default:
			n, ok := nameOf(l, own)
			if !ok {
				continue
			}
			if to[n] == nil {
				spaces, titles = append(spaces, n.space), append(titles, n.title)
			}
			to[n] = append(to[n], l)
		}
	}
	if len(to) > 0 {
		rows, err := db.Query(ctx, `SELECT k.space, k.title, p.id, p.title, s.key FROM unnest($3::text[], $4::text[]) k(space, title)
			CROSS JOIN LATERAL (
				SELECT id FROM (
					SELECT t.id, 1 AS after FROM page_links l JOIN pages t ON t.id = l.target_id AND t.status IN ('current', 'archived') WHERE l.page_id = $2 AND l.space_key = k.space AND l.title = k.title
					UNION ALL SELECT t.id, 2 FROM spaces o JOIN pages t ON t.space_id = o.id AND t.title = k.title AND t.status = 'current' WHERE o.key = k.space
					UNION ALL (SELECT t.id, 3 FROM page_versions v JOIN pages t ON t.id = v.page_id AND t.status IN ('current', 'archived') JOIN spaces o ON o.id = t.space_id
						WHERE v.title = k.title AND o.key = k.space ORDER BY v.created_at DESC, t.id DESC LIMIT 1)) f
				ORDER BY after LIMIT 1) found
			JOIN pages p ON p.id = found.id JOIN spaces s ON s.id = p.space_id WHERE`+access.VisiblePage, person, page, spaces, titles)
		if err != nil {
			return nil, err
		}
		var n name
		var id int64
		var title, space string
		_, err = pgx.ForEachRow(rows, []any{&n.space, &n.title, &id, &title, &space}, func() error {
			for _, l := range to[n] {
				l.Rename(space, title)
				l.Lead(strconv.FormatInt(id, 10), title)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(people) > 0 {
		rows, err := db.Query(ctx, `SELECT replace(id::text, '-', ''), replace(id::text, '-', ''), name FROM users WHERE id = ANY($1::text[]::uuid[])
			UNION ALL SELECT 'key ' || i.source_key, replace(u.id::text, '-', ''), u.name FROM imported_people i JOIN users u ON u.id = i.user_id WHERE i.source_key = ANY($2)`, accounts, keys)
		if err != nil {
			return nil, err
		}
		var who, id, called string
		_, err = pgx.ForEachRow(rows, []any{&who, &id, &called}, func() error {
			for _, l := range people[who] {
				l.Lead(id, called)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(doc)
}

// Mentioned are the accounts that a document mentions and the one before didn't.
// Either can be empty.
func Mentioned(ctx context.Context, db querier, document, before []byte) ([]string, error) {
	accounts, keys := map[string]bool{}, map[string]bool{}
	read := func(document []byte, there bool) error {
		if !storageformat.MayHaveLinks(document) {
			return nil
		}
		doc := new(storageformat.Node)
		if err := json.Unmarshal(document, doc); err != nil {
			return err
		}
		for l := range storageformat.Links(doc) {
			switch {
			case accountID.MatchString(l.Account):
				accounts[strings.ReplaceAll(l.Account, "-", "")] = there
			case l.UserKey != "" && !strings.ContainsRune(l.UserKey, 0):
				keys[l.UserKey] = there
			}
		}
		return nil
	}
	if err := read(document, true); err != nil {
		return nil, err
	}
	if err := read(before, false); err != nil {
		return nil, err
	}
	pick := func(all map[string]bool) []string {
		out := []string{}
		for id, there := range all {
			if there {
				out = append(out, id)
			}
		}
		return out
	}
	ids, by := pick(accounts), pick(keys)
	if len(ids)+len(by) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, "SELECT id::text FROM users WHERE id = ANY($1::text[]::uuid[]) UNION SELECT user_id::text FROM imported_people WHERE source_key = ANY($2)", ids, by)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Service answers the operations on links.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/pages", accounts.Require(s.find))
	mux.HandleFunc("GET "+auth.Path+"/pages/{id}/links-here", accounts.Require(s.here))
}

type found struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	SpaceKey  string `json:"spaceKey"`
	SpaceName string `json:"spaceName"`
}

// find lists pages to choose from.
func (s *Service) find(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	text, limit := strings.TrimSpace(q.Text("query")), q.Int("limit", 25, 1, 100)
	if utf8.RuneCountInString(text) > 255 {
		q.Wrong("query", "It can have at most 255 characters.")
	}
	if err := q.Err(); err != nil {
		return err
	}
	// First those that begin with it, and then what was changed last.
	rows, err := s.DB.Query(r.Context(), `SELECT p.id::text, p.title, s.key, s.name FROM pages p JOIN spaces s ON s.id = p.space_id
		WHERE p.status = 'current' AND strpos(lower(p.title), lower($2)) > 0 AND`+access.VisiblePage+`
		ORDER BY strpos(lower(p.title), lower($2)) > 1, p.modified_at DESC, p.id DESC LIMIT $3`, u.ID, text, limit)
	if err != nil {
		return err
	}
	results, err := pgx.CollectRows(rows, pgx.RowToStructByPos[found])
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results})
	return nil
}

var errMissing = httpapi.Fail(http.StatusNotFound, "The page was not found.")

// here lists the pages that link to one.
func (s *Service) here(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit, after := q.Int("limit", 25, 1, 100), q.Cursor("title")
	if err := q.Err(); err != nil {
		return err
	}
	var start httpapi.Cursor
	if after != nil {
		start = *after
	}
	var there bool
	if err := s.DB.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM pages p WHERE p.id = $2 AND"+access.VisiblePage+")", u.ID, id).Scan(&there); err != nil {
		return err
	}
	if !there {
		return errMissing
	}
	rows, err := s.DB.Query(r.Context(), `SELECT p.id, p.title, s.key, s.name FROM pages p JOIN spaces s ON s.id = p.space_id
		WHERE p.status = 'current' AND p.id <> $2 AND`+access.VisiblePage+` AND p.id IN (
			SELECT page_id FROM page_links WHERE target_id = $2
			UNION ALL SELECT l.page_id FROM pages t JOIN spaces o ON o.id = t.space_id JOIN page_links l ON l.target_id IS NULL AND l.space_key = o.key AND l.title = t.title
				WHERE t.id = $2 AND t.status = 'current')
			AND (NOT $3 OR (p.title, p.id) > ($4, $5)) ORDER BY p.title, p.id LIMIT $6`, u.ID, id, after != nil, start.Value, start.ID, limit+1)
	if err != nil {
		return err
	}
	base := s.Origin(r)
	links := api.ListLinks{Base: &base}
	results := []found{}
	var last, now int64
	var f found
	more := false
	_, err = pgx.ForEachRow(rows, []any{&now, &f.Title, &f.SpaceKey, &f.SpaceName}, func() error {
		if len(results) == limit {
			more = true
			return nil
		}
		last, f.ID = now, strconv.FormatInt(now, 10)
		results = append(results, f)
		return nil
	})
	if err != nil {
		return err
	}
	if more {
		next := q.Next(w, r, httpapi.Cursor{Sort: "title", Value: results[limit-1].Title, ID: last})
		links.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "_links": links})
	return nil
}
