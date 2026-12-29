// Package search finds pages by their title and text, and files by their name.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/labels"
	"github.com/occupysaas/sophidora/internal/links"
	"github.com/occupysaas/sophidora/internal/storageformat"
)

const (
	// maxQuery is in characters.
	maxQuery = 500
	// maxBody is how much of a page can be found, in bytes.
	maxBody = 1 << 20
	// indexLock lets one server at a time read what changed. Otherwise a slow one
	// could write an old text over a newer one.
	indexLock = 7_301_226
)

// Service answers searches, and keeps what they look in up to date.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/search", accounts.Require(inTime(patience, s.search)))
	mux.HandleFunc("GET /wiki/rest/api/search", accounts.Require(inTime(patience, s.compatible)))
}

// patience is how long one search may keep the database busy. Someone could
// otherwise stop everybody's work with a few that are hard to answer.
const patience = 20 * time.Second

func inTime(most time.Duration, next func(http.ResponseWriter, *http.Request, auth.User) error) func(http.ResponseWriter, *http.Request, auth.User) error {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		ctx, cancel := context.WithTimeout(r.Context(), most)
		defer cancel()
		err := next(w, r.WithContext(ctx), u)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return httpapi.Fail(http.StatusServiceUnavailable, "The search took too long. Ask for less at once.")
		}
		return err
	}
}

// Run reads what changed every second until ctx ends. After an error it waits longer.
func (s *Service) Run(ctx context.Context) {
	for {
		wait := time.Second
		if err := s.Index(ctx); err != nil && ctx.Err() == nil {
			slog.Error("prepare pages for search", "error", err)
			wait = time.Minute
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Index reads everything that changed. If another server is at it, it leaves
// that to the other.
func (s *Service) Index(ctx context.Context) error {
	for {
		more := false
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) (err error) {
			more, err = indexSome(ctx, tx)
			return err
		})
		if err != nil || !more {
			return err
		}
	}
}

func indexSome(ctx context.Context, tx pgx.Tx) (more bool, err error) {
	const most = 20
	var mine bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", indexLock).Scan(&mine); err != nil || !mine {
		return false, err
	}
	rows, err := tx.Query(ctx, "SELECT id, page_id, attachment_id FROM search_waiting ORDER BY id LIMIT $1", most)
	if err != nil {
		return false, err
	}
	type waiting struct {
		ID         int64
		Page, File *int64
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[waiting])
	if err != nil {
		return false, err
	}
	done := 0
	for _, w := range all {
		// Without waiting: whoever deletes the page or file has it locked, and needs
		// the row that waits next. It stays for the next time.
		lock, id, what := "SELECT true FROM pages WHERE id = $1 FOR KEY SHARE SKIP LOCKED", w.Page, "page"
		if w.File != nil {
			lock, id, what = "SELECT true FROM attachments a JOIN pages p ON p.id = a.page_id WHERE a.id = $1 FOR KEY SHARE SKIP LOCKED", w.File, "file"
		}
		var locked bool
		if err := tx.QueryRow(ctx, lock, *id).Scan(&locked); errors.Is(err, pgx.ErrNoRows) {
			continue
		} else if err != nil {
			return false, err
		}
		done++
		// Before reading, so that a change from now on waits again.
		if _, err := tx.Exec(ctx, "DELETE FROM search_waiting WHERE id = $1", w.ID); err != nil {
			return false, err
		}
		err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
			if w.Page != nil {
				if err := links.Index(ctx, tx, *w.Page); err != nil {
					return err
				}
				return indexPage(ctx, tx, *w.Page)
			}
			return indexFile(ctx, tx, *w.File)
		})
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if err != nil {
			// One page must not keep all others from being found.
			slog.Error("this can't be found by searching", "type", what, "id", *id, "error", err)
		}
	}
	return len(all) == most && done > 0, nil
}

func indexPage(ctx context.Context, tx pgx.Tx, page int64) error {
	var title string
	var document []byte
	err := tx.QueryRow(ctx, `SELECT p.title, v.document::text FROM pages p JOIN page_versions v ON v.page_id = p.id AND v.number = p.version WHERE p.id = $1`, page).Scan(&title, &document)
	if err != nil {
		return err
	}
	doc := new(storageformat.Node)
	if err := json.Unmarshal(document, doc); err != nil {
		return err
	}
	body := strings.ReplaceAll(storageformat.Words(doc), "\x00", "")
	if len(body) > maxBody {
		body = strings.ToValidUTF8(body[:maxBody], "")
	}
	_, err = tx.Exec(ctx, `INSERT INTO search_entries (page_id, body, words) VALUES ($1, $2, $3::text::tsvector)
		ON CONFLICT (page_id) WHERE attachment_id IS NULL DO UPDATE SET body = excluded.body, words = excluded.words`, page, body, vector(title, 'A', body))
	return err
}

func indexFile(ctx context.Context, tx pgx.Tx, file int64) error {
	var title string
	var page int64
	err := tx.QueryRow(ctx, "SELECT title, page_id FROM attachments WHERE id = $1", file).Scan(&title, &page)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO search_entries (page_id, attachment_id, words) VALUES ($1, $2, $3::text::tsvector)
		ON CONFLICT (attachment_id) DO UPDATE SET words = excluded.words`, page, file, vector(title, 'B', ""))
	return err
}

var accountID = regexp.MustCompile(`^[0-9a-f]{8}-?([0-9a-f]{4}-?){3}[0-9a-f]{12}$`)

func day(q *httpapi.Query, name string) *time.Time {
	text := q.Text(name)
	if text == "" {
		return nil
	}
	t, err := time.Parse(time.DateOnly, text)
	if err != nil {
		q.Wrong(name, "It must be a day, such as 2026-12-31.")
	}
	return &t
}

type result struct {
	api.SearchResult
	Excerpt []piece `json:"excerpt"`
}

// What each search reads. e is a page, or a file on it if there is an a.
const (
	columns = `a.id AS file, coalesce(a.title, p.title), p.id AS page, p.title AS page_title, e.body, s.id AS space, s.name,
		coalesce(a.modified_at, p.modified_at) AS modified, replace(coalesce(f.author_id, v.author_id)::text, '-', ''), p.status = 'archived'`
	tables = ` FROM search_entries e JOIN pages p ON p.id = e.page_id JOIN spaces s ON s.id = p.space_id
		JOIN page_versions v ON v.page_id = p.id AND v.number = p.version
		LEFT JOIN attachments a ON a.id = e.attachment_id LEFT JOIN attachment_versions f ON f.attachment_id = a.id AND f.number = a.version
		WHERE`
	// findable needs an argument, whether archived pages count too, and a parenthesis.
	findable = "(a.id IS NULL OR a.status = 'current') AND (p.status = 'current' OR p.status = 'archived' AND "
)

// read takes the columns, after others that go to more.
func read(row pgx.CollectableRow, wanted []string, more ...any) (out result, err error) {
	var page, space int64
	var file *int64
	var body string
	err = row.Scan(append(more, &file, &out.Title, &page, &out.PageTitle, &body, &space, &out.SpaceName, &out.ModifiedAt, &out.AuthorId, &out.Archived)...)
	out.PageId, out.SpaceId = fmt.Sprint(page), fmt.Sprint(space)
	out.Type, out.Id = "page", out.PageId
	if file != nil {
		out.Type, out.Id = "attachment", fmt.Sprint(*file)
	}
	out.Excerpt = excerpt(body, wanted)
	return out, err
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request, results []result, next *string) {
	base := s.Origin(r)
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "_links": api.ListLinks{Base: &base, Next: next}})
}

func (s *Service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	if q.Has("cql") {
		return s.byQuery(w, r, u)
	}
	query := q.Text("query")
	switch {
	case strings.TrimSpace(query) == "" && !q.Has("label"):
		q.Wrong("query", "Say what to look for, or a label.")
	case utf8.RuneCountInString(query) > maxQuery:
		q.Wrong("query", "It can have at most 500 characters.")
	}
	var space *int64
	if ids := q.IDs("spaceId", 1); len(ids) > 0 {
		space = &ids[0]
	}
	var author *string
	if id := q.Text("authorId"); id != "" {
		if author = &id; !accountID.MatchString(id) {
			q.Wrong("authorId", "It must be the id of an account.")
		}
	}
	var label *string
	if q.Has("label") {
		name, ok := labels.Clean(q.Text("label"))
		if label = &name; !ok {
			q.Wrong("label", "This can't be a label.")
		}
	}
	archived := q.Bool("archived")
	from, to := day(q, "modifiedAfter"), day(q, "modifiedBefore")
	if to != nil {
		end := to.AddDate(0, 0, 1)
		to = &end
	}
	limit, after := q.Int("limit", 25, 1, 100), q.Cursor("best")
	start := httpapi.Cursor{Value: "0"}
	if after != nil {
		start = *after
		if _, err := strconv.ParseFloat(start.Value, 32); err != nil {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
	}
	if err := q.Err(); err != nil {
		return err
	}
	var next *string
	results := []result{}
	wanted := terms(query)
	matching, exact, only := " AND e.words @@ $2::text::tsquery", "", ""
	if len(wanted) > 0 {
		only, exact = condition(wanted), whole(wanted)
	} else {
		matching = ""
	}
	// Without words, the label is all that counts.
	if len(wanted) > 0 || label != nil && strings.TrimSpace(query) == "" {
		rows, err := s.DB.Query(r.Context(), `SELECT * FROM (
				SELECT e.id, ts_rank(e.words, $2::text::tsquery, 1) + ts_rank(e.words, $11::text::tsquery, 1) AS rank, `+columns+tables+access.VisiblePage+matching+" AND "+findable+`$12)
					AND ($3::bigint IS NULL OR p.space_id = $3) AND ($4::uuid IS NULL OR coalesce(f.author_id, v.author_id) = $4)
					AND ($5::timestamptz IS NULL OR coalesce(a.modified_at, p.modified_at) >= $5) AND ($6::timestamptz IS NULL OR coalesce(a.modified_at, p.modified_at) < $6)
					AND ($13::text IS NULL OR a.id IS NULL AND EXISTS (SELECT FROM page_labels l WHERE l.page_id = p.id AND l.name = $13))
			) found WHERE NOT $7 OR (rank, id) < ($8::text::real, $9::bigint) ORDER BY rank DESC, id DESC LIMIT $10`,
			u.ID, only, space, author, from, to, after != nil, start.Value, start.ID, limit+1, exact, archived, label)
		if err != nil {
			return err
		}
		var lastRank float32
		var lastID int64
		var more bool
		_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
			var none struct{}
			if len(results) == limit {
				more = true
				return none, nil
			}
			var id int64
			var rank float32
			out, err := read(row, wanted, &id, &rank)
			if err != nil {
				return none, err
			}
			lastRank, lastID = rank, id
			results = append(results, out)
			return none, nil
		})
		if err != nil {
			return err
		}
		if more {
			address := q.Next(w, r, httpapi.Cursor{Sort: "best", Value: strconv.FormatFloat(float64(lastRank), 'g', -1, 32), ID: lastID})
			next = &address
		}
	}
	s.answer(w, r, results, next)
	return nil
}
