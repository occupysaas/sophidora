package pages

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/links"
	"github.com/occupysaas/sophidora/internal/notifications"
)

// gap is the distance between neighbours. Twenty moves to the same spot fit in
// between before the pages there are numbered again.
const gap = 1 << 20

var errNoSpace = httpapi.Invalid(map[string]string{"spaceId": "There is no such space."})

// lockSpace lets only one request at a time change the tree of a space. Two
// moves at once could otherwise put two pages below each other. It returns the
// space's home page.
func lockSpace(ctx context.Context, tx pgx.Tx, space int64) (home *int64, err error) {
	err = tx.QueryRow(ctx, "SELECT homepage_id FROM spaces WHERE id = $1 FOR NO KEY UPDATE", space).Scan(&home)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNoSpace
	}
	return home, err
}

// checkParent makes sure that page can be below parent, which the person must
// be able to see. page is 0 for a new one.
func checkParent(ctx context.Context, tx pgx.Tx, person string, space, page int64, parent *int64) error {
	if parent == nil {
		return nil
	}
	var found, below bool
	err := tx.QueryRow(ctx, `WITH RECURSIVE up AS (
			SELECT p.id, p.parent_id FROM pages p WHERE p.id = $2 AND p.space_id = $3 AND p.status = 'current' AND`+visible+`
			UNION SELECT p.id, p.parent_id FROM pages p JOIN up ON p.id = up.parent_id)
		SELECT count(*) > 0, coalesce(bool_or(id = $4), false) FROM up`, person, *parent, space, page).Scan(&found, &below)
	if err != nil {
		return err
	}
	if !found {
		return httpapi.Invalid(map[string]string{"parentId": "Choose a page in the same space."})
	}
	if below {
		return httpapi.Invalid(map[string]string{"parentId": "A page can't be below itself."})
	}
	return nil
}

const siblings = " FROM pages WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::bigint AND status = 'current'"

func lastPlace(ctx context.Context, tx pgx.Tx, space int64, parent *int64) (place int64, err error) {
	err = tx.QueryRow(ctx, "SELECT coalesce(max(place), 0) + $3"+siblings, space, parent, int64(gap)).Scan(&place)
	return place, err
}

func put(ctx context.Context, tx pgx.Tx, id int64, parent *int64, place int64) error {
	_, err := tx.Exec(ctx, "UPDATE pages SET parent_id = $2, place = $3 WHERE id = $1", id, parent, place)
	return err
}

// placeAfter finds a place for page behind after, or before all others if that is nil.
func placeAfter(ctx context.Context, tx pgx.Tx, person string, space, page int64, parent, after *int64) (int64, error) {
	for {
		var before *int64
		if after != nil {
			err := tx.QueryRow(ctx, "SELECT place"+siblings+" AND id = $3 AND id <> $4 AND id NOT IN (SELECT hidden_pages($5))", space, parent, *after, page, person).Scan(&before)
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, httpapi.Invalid(map[string]string{"after": "Choose a page with the same parent."})
			}
			if err != nil {
				return 0, err
			}
		}
		var next *int64
		err := tx.QueryRow(ctx, "SELECT min(place)"+siblings+" AND id <> $3 AND ($4::bigint IS NULL OR (place, id) > ($4, $5))", space, parent, page, before, after).Scan(&next)
		if err != nil {
			return 0, err
		}
		switch {
		case before == nil && next == nil:
			return gap, nil
		case next == nil:
			return *before + gap, nil
		case before == nil:
			return *next - gap, nil
		case *next-*before > 1:
			return *before + (*next-*before)/2, nil
		}
		if err := number(ctx, tx, space, parent, 0, 0); err != nil {
			return 0, err
		}
	}
}

// number gives the pages below parent places with wide gaps again. The children
// of gone, if it isn't 0, go where that page is, at the place there.
func number(ctx context.Context, tx pgx.Tx, space int64, parent *int64, gone, there int64) error {
	_, err := tx.Exec(ctx, `UPDATE pages SET parent_id = $2, place = o.n * $3 FROM (
			SELECT id, row_number() OVER (ORDER BY CASE WHEN parent_id = $4 THEN $5 ELSE place END, place, id) n FROM pages
			WHERE space_id = $1 AND (parent_id IS NOT DISTINCT FROM $2::bigint AND status = 'current' OR parent_id = $4) AND id <> $4) o
		WHERE pages.id = o.id`, space, parent, int64(gap), gone, there)
	return err
}

func (s *Service) move(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.PageMove](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	parent, _ := optionalID("parentId", body.ParentId, problems)
	after, _ := optionalID("after", body.After, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	_, err = s.change(r, u, access.Edit, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		if err := checkParent(r.Context(), tx, u.ID, p.space, p.id, parent); err != nil {
			return err
		}
		place, err := placeAfter(r.Context(), tx, u.ID, p.space, p.id, parent, after)
		if err != nil {
			return err
		}
		return put(r.Context(), tx, p.id, parent, place)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// below reads one part of the pages below parent, in order.
func (s *Service) below(r *http.Request, q *httpapi.Query, w http.ResponseWriter, u auth.User, space int64, parent *int64, limit int, after *httpapi.Cursor, each func(id, place int64, title string, more bool)) (*string, error) {
	start := after
	if start == nil {
		start = &httpapi.Cursor{Value: "0"}
	}
	place, ok := parsePlace(start.Value)
	if !ok {
		return nil, httpapi.Invalid(map[string]string{"cursor": "Use the one from the answer before."})
	}
	rows, err := s.DB.Query(r.Context(), `SELECT p.id, p.place, p.title, EXISTS (SELECT FROM pages c WHERE c.space_id = p.space_id AND c.parent_id = p.id AND c.status = 'current'
			AND c.id NOT IN (SELECT hidden_pages($1)))
		FROM pages p WHERE`+visible+` AND p.space_id = $2 AND p.parent_id IS NOT DISTINCT FROM $3::bigint AND p.status = 'current' AND (NOT $4 OR (p.place, p.id) > ($5, $6))
		ORDER BY p.place, p.id LIMIT $7`, u.ID, space, parent, after != nil, place, start.ID, limit+1)
	if err != nil {
		return nil, err
	}
	var next *string
	var last httpapi.Cursor
	n := 0
	var id, at int64
	var title string
	var more bool
	_, err = pgx.ForEachRow(rows, []any{&id, &at, &title, &more}, func() error {
		if n++; n > limit {
			address := q.Next(w, r, last)
			next = &address
			return nil
		}
		last = httpapi.Cursor{Sort: "place", Value: fmt.Sprint(at), ID: id}
		each(id, at, title, more)
		return nil
	})
	return next, err
}

func parsePlace(text string) (place int64, ok bool) {
	_, err := fmt.Sscanf(text, "%d", &place)
	return place, err == nil
}

func (s *Service) tree(w http.ResponseWriter, r *http.Request, u auth.User) error {
	space, err := s.space(r, u)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	var parent *int64
	if ids := q.IDs("parentId", 1); ids != nil {
		parent = &ids[0]
	}
	limit, after := q.Int("limit", 100, 1, 100), q.Cursor("place")
	if err := q.Err(); err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.Tree{Results: []api.TreeItem{}, UnderscoreLinks: api.ListLinks{Base: &base}}
	answer.UnderscoreLinks.Next, err = s.below(r, q, w, u, space, parent, limit, after, func(id, _ int64, title string, more bool) {
		answer.Results = append(answer.Results, api.TreeItem{Id: text(id), Title: title, HasChildren: more})
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) children(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit, after := q.Int("limit", 25, 1, 250), q.Cursor("place")
	if err := q.Err(); err != nil {
		return err
	}
	p, err := find(r.Context(), s.DB, u.ID, id, false, "")
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.Children{Results: []api.Child{}, UnderscoreLinks: api.ListLinks{Base: &base}}
	answer.UnderscoreLinks.Next, err = s.below(r, q, w, u, p.space, &p.id, limit, after, func(id, place int64, title string, _ bool) {
		answer.Results = append(answer.Results, api.Child{Id: text(id), Title: title, Status: "current", Type: "page", SpaceId: text(p.space), ChildPosition: int(place)})
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// descendants lists what is below a page, one level after the other.
func (s *Service) descendants(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit, depth, after := q.Int("limit", 25, 1, 250), q.Int("depth", 2, 1, 10), q.Cursor("depth")
	var level, place, last int64
	if after != nil {
		if _, err := fmt.Sscanf(after.Value, "%d:%d", &level, &place); err != nil {
			q.Wrong("cursor", "Use the one from the answer before.")
		}
		last = after.ID
	}
	if err := q.Err(); err != nil {
		return err
	}
	p, err := find(r.Context(), s.DB, u.ID, id, false, "")
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `WITH RECURSIVE down AS (
			SELECT id, 1 AS depth FROM pages WHERE space_id = $2 AND parent_id = $3 AND status = 'current'
			UNION ALL SELECT o.id, depth + 1 FROM pages o JOIN down ON o.parent_id = down.id WHERE o.space_id = $2 AND o.status = 'current' AND depth < $4)
		SELECT p.id, p.parent_id, p.title, p.place, down.depth FROM down JOIN pages p ON p.id = down.id
		WHERE`+visible+` AND (NOT $5 OR (down.depth, p.place, p.id) > ($6, $7, $8)) ORDER BY down.depth, p.place, p.id LIMIT $9`,
		u.ID, p.space, id, depth, after != nil, level, place, last, limit+1)
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.Descendants{Results: []api.Descendant{}, UnderscoreLinks: api.ListLinks{Base: &base}}
	var page, parent, at int64
	var title string
	var below int
	_, err = pgx.ForEachRow(rows, []any{&page, &parent, &title, &at, &below}, func() error {
		if n := len(answer.Results); n == limit {
			before := answer.Results[n-1]
			next := q.Next(w, r, httpapi.Cursor{Sort: "depth", Value: fmt.Sprintf("%d:%d", before.Depth, before.ChildPosition), ID: last})
			answer.UnderscoreLinks.Next = &next
			return nil
		}
		last = page
		answer.Results = append(answer.Results, api.Descendant{Id: text(page), ParentId: text(parent), Title: title, Status: "current", Type: "page", Depth: below, ChildPosition: int(at)})
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// ancestors gives the nearest ones, the highest first. Whoever wants more asks
// again for the first of them.
func (s *Service) ancestors(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit := q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `WITH RECURSIVE up AS (
			SELECT p.id, p.parent_id, 0 AS n FROM pages p WHERE p.id = $3 AND`+visible+`
			UNION ALL SELECT p.id, p.parent_id, n + 1 FROM pages p JOIN up ON p.id = up.parent_id WHERE n < $2)
		SELECT id FROM up ORDER BY n DESC`, u.ID, limit, id)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return errMissing
	}
	answer := api.Ancestors{Results: []api.Ancestor{}}
	for _, id := range ids[:len(ids)-1] {
		answer.Results = append(answer.Results, api.Ancestor{Id: text(id), Type: "page"})
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) copy(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.Read[api.PageCopy](w, r)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	title := checkTitle(body.Title, problems)
	parent, _ := optionalID("parentId", body.ParentId, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	var made *page
	_, err = s.change(r, u, access.Create, func(tx pgx.Tx, p *page, _ access.Rights) error {
		if err := inUse(p); err != nil {
			return err
		}
		if err := checkParent(r.Context(), tx, u.ID, p.space, 0, parent); err != nil {
			return err
		}
		// Read all of it first: the copy can end up inside what is copied.
		type original struct {
			ID, Parent int64
			Title      string
		}
		var all []original
		if body.WithChildren != nil && *body.WithChildren {
			rows, err := tx.Query(r.Context(), `WITH RECURSIVE down AS (
					SELECT id, parent_id, title, place, 1 AS depth FROM pages WHERE space_id = $1 AND parent_id = $2 AND status = 'current' AND id NOT IN (SELECT hidden_pages($4))
					UNION ALL SELECT p.id, p.parent_id, p.title, p.place, depth + 1 FROM pages p JOIN down ON p.space_id = $1 AND p.parent_id = down.id WHERE p.status = 'current' AND p.id NOT IN (SELECT hidden_pages($4)))
				SELECT id, parent_id, title FROM down ORDER BY depth, place, id LIMIT $3`, p.space, p.id, maxCopied, u.ID)
			if err != nil {
				return err
			}
			if all, err = pgx.CollectRows(rows, pgx.RowToStructByPos[original]); err != nil {
				return err
			}
			if len(all) == maxCopied {
				return httpapi.Fail(http.StatusBadRequest, "There are too many pages below this one to copy at once.")
			}
		}
		id, err := duplicate(r.Context(), tx, p.id, parent, title, u.ID)
		if err != nil {
			return err
		}
		copies := map[int64]int64{p.id: id}
		for _, o := range all {
			free, err := freeTitle(r.Context(), tx, p.space, title+": "+o.Title)
			if err != nil {
				return err
			}
			to := copies[o.Parent]
			if copies[o.ID], err = duplicate(r.Context(), tx, o.ID, &to, free, u.ID); err != nil {
				return err
			}
		}
		// One is enough for all of them.
		if err := notifications.Copied(r.Context(), tx, u.ID, id); err != nil {
			return err
		}
		made, err = find(r.Context(), tx, u.ID, id, false, "")
		return err
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusCreated, made)
}

// duplicate copies the newest version of a page and its restriction to a new one,
// without reading them. Whoever copies it is the owner of the copy.
func duplicate(ctx context.Context, tx pgx.Tx, from int64, parent *int64, title, user string) (id int64, err error) {
	var space int64
	if err := tx.QueryRow(ctx, "SELECT space_id FROM pages WHERE id = $1", from).Scan(&space); err != nil {
		return 0, err
	}
	place, err := lastPlace(ctx, tx, space, parent)
	if err != nil {
		return 0, err
	}
	err = tx.QueryRow(ctx, "INSERT INTO pages (space_id, parent_id, title, place, author_id, owner_id, restriction) SELECT $1, $2, $3, $4, $5, $5, restriction FROM pages WHERE id = $6 RETURNING id",
		space, parent, title, place, user, from).Scan(&id)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO page_restrictions (page_id, user_id, group_id, can_edit) SELECT $1, user_id, group_id, can_edit FROM page_restrictions WHERE page_id = $2 ORDER BY id", id, from); err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO page_versions (page_id, number, title, document, author_id)
		SELECT $1, 1, $2, v.document, $3 FROM pages p JOIN page_versions v ON v.page_id = p.id AND v.number = p.version WHERE p.id = $4`, id, title, user, from)
	if err != nil {
		return 0, err
	}
	// The files too, without a second copy of what is in them.
	_, err = tx.Exec(ctx, `WITH old AS (SELECT a.title, v.file_id, v.comment FROM attachments a JOIN attachment_versions v ON v.attachment_id = a.id AND v.number = a.version
			WHERE a.page_id = $1 AND a.status = 'current'),
		new AS (INSERT INTO attachments (page_id, title) SELECT $2, title FROM old RETURNING id, title)
		INSERT INTO attachment_versions (attachment_id, number, file_id, author_id, comment) SELECT new.id, 1, old.file_id, $3, old.comment FROM new JOIN old USING (title)`, from, id, user)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO page_labels (page_id, name) SELECT $1, name FROM page_labels WHERE page_id = $2", id, from); err != nil {
		return 0, err
	}
	return id, links.Copy(ctx, tx, from, id)
}

// freeTitle adds a number to a title that another page has, and shortens it to fit.
func freeTitle(ctx context.Context, tx pgx.Tx, space int64, title string) (string, error) {
	for n := 1; ; n++ {
		end := ""
		if n > 1 {
			end = fmt.Sprintf(" (%d)", n)
		}
		try := title
		if most := 255 - len(end); utf8.RuneCountInString(try) > most {
			try = string([]rune(try)[:most])
		}
		var taken bool
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pages WHERE space_id = $1 AND title = $2 AND status = 'current')", space, try+end).Scan(&taken)
		if err != nil || !taken {
			return try + end, err
		}
	}
}
