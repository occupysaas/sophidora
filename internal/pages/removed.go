package pages

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

func (s *Service) removedRoutes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/spaces/{id}/removed", accounts.Require(s.removed))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/remove", accounts.Require(s.remove))
	mux.HandleFunc("POST "+auth.Path+"/pages/{id}/bring-back", accounts.Require(s.bringBack))
	mux.HandleFunc("DELETE "+auth.Path+"/pages/{id}/removed", accounts.Require(s.purge))
}

var (
	errArchived = httpapi.Fail(http.StatusBadRequest, "The page is archived. Bring it back first.")
	errNotInUse = httpapi.Fail(http.StatusBadRequest, "The page is in the trash or the archive.")
	errInUse    = httpapi.Fail(http.StatusBadRequest, "The page isn't in the trash or the archive.")
	errOpens    = httpapi.Fail(http.StatusBadRequest, "Only some people may see a page above it that isn't in use. Bring that one back first.")
)

// inUse returns an error for a page that can't change: one that is in the trash
// or the archive.
func inUse(p *page) error {
	switch p.status {
	case "current":
		return nil
	case "archived":
		return errArchived
	}
	return errTrashed
}

// together are the page $1 of the space $2 and those below it that went to the
// trash or the archive with it.
const together = `WITH RECURSIVE gone AS (
		SELECT id, status, removed_at FROM pages WHERE id = $1 AND space_id = $2
		UNION ALL SELECT c.id, c.status, c.removed_at FROM pages c JOIN gone g ON c.space_id = $2 AND c.parent_id = g.id AND c.status = g.status AND c.removed_at = g.removed_at)`

// takeAway moves a locked page to the trash or the archive. The pages below it go
// with it, or else move up to where it was.
func takeAway(ctx context.Context, tx pgx.Tx, p *page, to string, below bool, person string) error {
	ids := []int64{p.id}
	// What is below an archived page is archived too, and has nowhere to go.
	below = below || p.status == "archived"
	if below {
		rows, err := tx.Query(ctx, `WITH RECURSIVE down AS (
				SELECT id FROM pages WHERE id = $1
				UNION ALL SELECT c.id FROM pages c JOIN down ON c.space_id = $2 AND c.parent_id = down.id WHERE c.status = 'current' OR c.status = 'archived' AND $3)
			SELECT id FROM down`, p.id, p.space, to == "trashed")
		if err != nil {
			return err
		}
		if ids, err = pgx.CollectRows(rows, pgx.RowTo[int64]); err != nil {
			return err
		}
		if err := mayChangeAll(ctx, tx, person, ids); err != nil {
			return err
		}
	}
	var home bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM spaces WHERE homepage_id = ANY($1))", ids).Scan(&home); err != nil {
		return err
	}
	if home {
		return httpapi.Fail(http.StatusBadRequest, "The space's home page would go. Choose another one first.")
	}
	if !below {
		if err := keepHidden(ctx, tx, p); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE pages SET status = $2, removed_from = status, removed_at = now(), removed_by = $3 WHERE id = ANY($1)", ids, to, person)
	if err != nil || below {
		return err
	}
	var children bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pages WHERE space_id = $1 AND parent_id = $2)", p.space, p.id).Scan(&children); err != nil || !children {
		return err
	}
	return number(ctx, tx, p.space, p.parent, p.id, p.place)
}

// mayChangeAll refuses if someone can't see or edit one of the pages.
func mayChangeAll(ctx context.Context, tx pgx.Tx, person string, ids []int64) error {
	var kept bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pages p WHERE p.id = ANY($2) AND
		(p.id IN (SELECT hidden_pages($1)) OR p.restriction <> 'none' AND NOT page_admits($1, p, true)))`, person, ids).Scan(&kept)
	if err == nil && kept {
		err = httpapi.Fail(http.StatusForbidden, "Below it are pages that you can't change.")
	}
	return err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[struct {
		To    string `json:"to"`
		Below bool   `json:"below"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.To != "trashed" && body.To != "archived" {
		return httpapi.Invalid(map[string]string{"to": "It must be trashed or archived."})
	}
	_, err = s.change(r, u, access.Delete, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if p.status == "trashed" || p.status == body.To {
			return inUse(p)
		}
		return takeAway(r.Context(), tx, p, body.To, body.Below, u.ID)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// bringBack returns a page with those that went with it to what they were before.
func (s *Service) bringBack(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.change(r, u, access.Delete, func(tx pgx.Tx, p *page, _ access.Rights) error {
		return putBack(r.Context(), tx, p, u.ID)
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, p)
}

func putBack(ctx context.Context, tx pgx.Tx, p *page, person string) error {
	if p.status == "current" {
		return errInUse
	}
	// What was archived when it went to the trash is archived again.
	to := "current"
	if p.status == "trashed" {
		if err := tx.QueryRow(ctx, "SELECT removed_from FROM pages WHERE id = $1", p.id).Scan(&to); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, together+" SELECT id FROM gone", p.id, p.space)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if err := mayChangeAll(ctx, tx, person, ids); err != nil {
		return err
	}
	// It goes below the nearest page above it that is still there.
	var parent *int64
	var opens bool
	err = tx.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT parent_id AS id, 1 AS n FROM pages WHERE id = $1
			UNION ALL SELECT p.parent_id, n + 1 FROM up JOIN pages p ON p.id = up.id),
		above AS (SELECT p.id, n, p.restriction, p.status = 'current' OR p.status = 'archived' AND $2 = 'archived' AS there FROM up JOIN pages p ON p.id = up.id),
		nearest AS (SELECT id, n FROM above WHERE there ORDER BY n LIMIT 1)
		SELECT (SELECT id FROM nearest), EXISTS (SELECT FROM above WHERE restriction = 'view' AND n < coalesce((SELECT n FROM nearest), 1000000000))`, p.id, to).Scan(&parent, &opens)
	if err != nil {
		return err
	}
	if opens {
		return errOpens
	}
	if (parent == nil) != (p.parent == nil) || parent != nil && *parent != *p.parent {
		place, err := lastPlace(ctx, tx, p.space, parent)
		if err != nil {
			return err
		}
		if err := put(ctx, tx, p.id, parent, place); err != nil {
			return err
		}
	}
	const back = `UPDATE pages p SET status = CASE p.status WHEN 'trashed' THEN p.removed_from ELSE 'current' END,
		removed_at = CASE WHEN p.status = 'trashed' AND p.removed_from = 'archived' THEN now() END WHERE id = ANY($1)`
	// Another page can have the title by now, also one that comes back with it.
	// Those get another one, after all others are back.
	rows, err = tx.Query(ctx, `SELECT p.id, p.version, p.title FROM pages p WHERE p.id = ANY($1) AND (p.status = 'archived' OR p.removed_from = 'current')
		AND EXISTS (SELECT FROM pages o WHERE o.space_id = p.space_id AND o.title = p.title
			AND (o.status = 'current' OR o.id = ANY($1) AND o.id < p.id AND (o.status = 'archived' OR o.removed_from = 'current'))) ORDER BY p.id`, ids)
	if err != nil {
		return err
	}
	type taken struct {
		ID     int64
		Latest int
		Title  string
	}
	later, err := pgx.CollectRows(rows, pgx.RowToStructByPos[taken])
	if err != nil {
		return err
	}
	waiting := make([]int64, 0, len(later))
	for _, o := range later {
		waiting = append(waiting, o.ID)
	}
	if _, err := tx.Exec(ctx, back+" AND id <> ALL($2)", ids, waiting); err != nil {
		return err
	}
	for _, o := range later {
		title, err := freeTitle(ctx, tx, p.space, o.Title)
		if err != nil {
			return err
		}
		if err := publish(ctx, tx, &page{id: o.ID, space: p.space, latest: o.Latest}, title, nil, "", person); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, back, []int64{o.ID}); err != nil {
			return err
		}
	}
	return nil
}

// forGood deletes pages that are in the trash. What else is below them there
// stays, and is still only for those who could see it.
func forGood(ctx context.Context, tx pgx.Tx, p *page, ids []int64) error {
	_, err := tx.Exec(ctx, `WITH rest AS (
			UPDATE pages c SET parent_id = $3, restriction = CASE WHEN EXISTS (SELECT FROM pages WHERE id = ANY($2) AND restriction = 'view') THEN 'view' ELSE c.restriction END
			WHERE c.space_id = $1 AND c.parent_id = ANY($2) AND c.id <> ALL($2) RETURNING id)
		DELETE FROM page_restrictions WHERE page_id IN (SELECT id FROM rest) AND EXISTS (SELECT FROM pages WHERE id = ANY($2) AND restriction = 'view')`, p.space, ids, p.parent)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "DELETE FROM pages WHERE id = ANY($1)", ids)
	return err
}

// purge deletes a page in the trash for good, with those that went there with it.
func (s *Service) purge(w http.ResponseWriter, r *http.Request, u auth.User) error {
	_, err := s.change(r, u, access.Delete, func(tx pgx.Tx, p *page, rights access.Rights) error {
		if p.status != "trashed" {
			return errNotTrashed
		}
		rows, err := tx.Query(r.Context(), together+" SELECT id FROM gone", p.id, p.space)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		var others bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM pages WHERE id = ANY($1) AND owner_id <> $2)", ids, u.ID).Scan(&others); err != nil {
			return err
		}
		if others && !rights.Has(access.Administer) {
			return errNotOwner
		}
		return forGood(r.Context(), tx, p, ids)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

type removedPage struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	RemovedAt time.Time `json:"removedAt"`
	RemovedBy *string   `json:"removedBy"`
	Below     int       `json:"below"`
	row       int64
}

// removed lists what is in the trash or the archive of a space. Pages that went
// together are one entry.
func (s *Service) removed(w http.ResponseWriter, r *http.Request, u auth.User) error {
	space, err := s.space(r, u)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	status, limit, after := q.OneOf("status", "trashed", "archived"), q.Int("limit", 25, 1, 100), q.Cursor("removed")
	if status == "" {
		status = "trashed"
	}
	start := httpapi.Cursor{Value: time.Time{}.Format(time.RFC3339Nano)}
	if after != nil {
		start = *after
		if _, err := time.Parse(time.RFC3339Nano, start.Value); err != nil {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
	}
	if err := q.Err(); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `WITH found AS (SELECT p.* FROM pages p WHERE`+visible+` AND p.space_id = $2 AND p.status = $3
			AND NOT EXISTS (SELECT FROM pages up WHERE up.id = p.parent_id AND up.status = p.status AND up.removed_at = p.removed_at)
			AND (NOT $4 OR (p.removed_at, p.id) < ($5::timestamptz, $6)) ORDER BY p.removed_at DESC, p.id DESC LIMIT $7)
		SELECT p.id, p.title, p.removed_at, replace(p.removed_by::text, '-', ''), (WITH RECURSIVE down AS (
				SELECT c.id FROM pages c WHERE c.space_id = p.space_id AND c.parent_id = p.id AND c.status = p.status AND c.removed_at = p.removed_at
				UNION ALL SELECT c.id FROM pages c JOIN down ON c.space_id = p.space_id AND c.parent_id = down.id AND c.status = p.status AND c.removed_at = p.removed_at)
			SELECT count(*) FROM down WHERE id NOT IN (SELECT hidden_pages($1)))
		FROM found p ORDER BY p.removed_at DESC, p.id DESC`, u.ID, space, status, after != nil, start.Value, start.ID, limit+1)
	if err != nil {
		return err
	}
	results, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (removedPage, error) {
		var p removedPage
		err := row.Scan(&p.row, &p.Title, &p.RemovedAt, &p.RemovedBy, &p.Below)
		p.ID = text(p.row)
		return p, err
	})
	if err != nil {
		return err
	}
	rights, err := access.In(r.Context(), s.DB, u.ID, space)
	if err != nil {
		return err
	}
	links := map[string]string{"base": s.Origin(r)}
	if len(results) > limit {
		results = results[:limit]
		last := results[limit-1]
		links["next"] = q.Next(w, r, httpapi.Cursor{Sort: "removed", Value: last.RemovedAt.Format(time.RFC3339Nano), ID: last.row})
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": results, "canChange": rights.Has(access.Delete), "_links": links})
	return nil
}
