// Package spaces keeps the wiki's spaces. Each holds the pages of one team or topic.
package spaces

import (
	"context"
	"errors"
	"net/http"
	"net/url"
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
	"github.com/occupysaas/sophidora/internal/pages"
)

const (
	maxName        = 200
	maxDescription = 5000
)

// Service answers the operations on spaces.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

// Routes adds the operations. Everyone who is signed in can create spaces.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET /wiki/api/v2/spaces", accounts.Require(s.list))
	mux.HandleFunc("POST /wiki/api/v2/spaces", accounts.Require(s.create))
	mux.HandleFunc("GET /wiki/api/v2/spaces/{id}", accounts.Require(s.get))
	mux.HandleFunc("GET "+auth.Path+"/spaces", accounts.Require(s.find))
	mux.HandleFunc("PUT "+auth.Path+"/spaces/{id}", accounts.Require(s.update))
}

var errMissing = httpapi.Fail(http.StatusNotFound, "The space was not found.")

const columns = `s.id, s.key, s.name, s.description, s.type, s.status, replace(s.author_id::text, '-', ''),
	replace(s.owner_id::text, '-', ''), s.created_at, s.homepage_id::text`

// space is one row. description is only sent if the request asks for it.
type space struct {
	api.Space
	id          int64
	description string
}

func (s *Service) scan(r *http.Request, row pgx.Row, more ...any) (space, error) {
	var o space
	err := row.Scan(append([]any{&o.id, &o.Key, &o.Name, &o.description, &o.Type, &o.Status, &o.AuthorId, &o.SpaceOwnerId, &o.CreatedAt, &o.HomepageId}, more...)...)
	base := s.Origin(r)
	o.Id = strconv.FormatInt(o.id, 10)
	o.UnderscoreLinks = api.WebLinks{Base: &base, Webui: "/spaces/" + url.PathEscape(o.Key)}
	return o, err
}

func (o *space) describe() {
	o.Description.Plain = &struct {
		Representation api.SpaceDescriptionPlainRepresentation `json:"representation"`
		Value          string                                  `json:"value"`
	}{"plain", o.description}
}

// sorts has the expression for each way to sort. Ids decide between equal ones.
var sorts = map[string]string{"id": "''::text", "key": "lower(s.key)", "name": "lower(s.name)"}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	ids, keys := q.IDs("ids", 250), q.List("keys", 250)
	kind, status := q.OneOf("type", "global", "personal"), q.OneOf("status", "current", "archived")
	sort := q.OneOf("sort", "id", "-id", "key", "-key", "name", "-name")
	describe := q.OneOf("description-format", "plain") != ""
	limit := q.Int("limit", 25, 1, 250)
	if sort == "" {
		sort = "id"
	}
	after := q.Cursor(sort)
	if err := q.Err(); err != nil {
		return err
	}

	name, down := strings.CutPrefix(sort, "-")
	by, compare, way := sorts[name], ">", "ASC"
	if down {
		compare, way = "<", "DESC"
	}
	start := after
	if start == nil {
		start = &httpapi.Cursor{}
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+columns+`, `+by+` FROM spaces s
		WHERE ($1::bigint[] IS NULL OR s.id = ANY($1))
		AND ($2::text[] IS NULL OR lower(s.key) IN (SELECT lower(k) FROM unnest($2::text[]) k))
		AND ($3 = '' OR s.type = $3) AND ($4 = '' OR s.status = $4)
		AND (NOT $5 OR (`+by+`, s.id) `+compare+` ($6, $7::bigint))
		AND s.id IN (SELECT spaces_allowing($9, 'view'))
		ORDER BY `+by+` `+way+`, s.id `+way+` LIMIT $8`,
		ids, keys, kind, status, after != nil, start.Value, start.ID, limit+1, u.ID)
	if err != nil {
		return err
	}
	var values []string
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (space, error) {
		var value string
		o, err := s.scan(r, row, &value)
		values = append(values, value)
		return o, err
	})
	if err != nil {
		return err
	}

	base := s.Origin(r)
	answer := api.Spaces{Results: []api.Space{}, UnderscoreLinks: api.ListLinks{Base: &base}}
	if len(found) > limit {
		found = found[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: sort, Value: values[limit-1], ID: found[limit-1].id})
		answer.UnderscoreLinks.Next = &next
	}
	for _, o := range found {
		if describe {
			o.describe()
		}
		answer.Results = append(answer.Results, o.Space)
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	describe := q.OneOf("description-format", "plain") != ""
	if err := q.Err(); err != nil {
		return err
	}
	o, err := s.scan(r, s.DB.QueryRow(r.Context(), "SELECT "+columns+" FROM spaces s WHERE s.id = $1 AND s.id IN (SELECT spaces_allowing($2, 'view'))", id, u.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return errMissing
	}
	if err != nil {
		return err
	}
	if describe {
		o.describe()
	}
	httpapi.JSON(w, http.StatusOK, o.Space)
	return nil
}

var newKey = regexp.MustCompile(`^[A-Za-z0-9]{1,255}$`)

// Create validates and inserts a space with its home page, returning its id.
func Create(ctx context.Context, db *pgxpool.Pool, u auth.User, key, name, description string, private bool) (int64, error) {
	problems := map[string]string{}
	if !newKey.MatchString(key) {
		problems["key"] = "Use 1 to 255 letters from A to Z and digits."
	}
	name = checkName(name, problems)
	checkDescription(description, problems)
	if len(problems) > 0 {
		return 0, httpapi.Invalid(problems)
	}
	var id int64
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "INSERT INTO spaces (key, name, description, author_id, owner_id) VALUES ($1, $2, $3, $4, $4) RETURNING id",
			key, name, description, u.ID).Scan(&id)
		if err != nil {
			return err
		}
		if !private {
			if err := access.Open(ctx, tx, id); err != nil {
				return err
			}
		}
		return pages.AddHome(ctx, tx, id, name, u.ID)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "spaces_key" {
		return 0, httpapi.Invalid(map[string]string{"key": "Another space has this key."})
	}
	return id, err
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, err := httpapi.ReadKnown[api.SpaceCreate](w, r)
	if err != nil {
		return err
	}
	description := ""
	if body.Description != nil {
		description = body.Description.Value
		if body.Description.Representation != "plain" {
			return httpapi.Invalid(map[string]string{"description": "Send it as plain text."})
		}
	}
	id, err := Create(r.Context(), s.DB, u, body.Key, body.Name, description, body.CreatePrivateSpace != nil && *body.CreatePrivateSpace)
	if err != nil {
		return err
	}
	o, err := s.scan(r, s.DB.QueryRow(r.Context(), "SELECT "+columns+" FROM spaces s WHERE s.id = $1", id))
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, o.Space)
	return nil
}

func checkName(name string, problems map[string]string) string {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		problems["name"] = "Enter a name of up to 200 characters."
	}
	return name
}

func checkDescription(text string, problems map[string]string) {
	if utf8.RuneCountInString(text) > maxDescription {
		problems["description"] = "It can have at most 5000 characters."
	}
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	body, err := httpapi.Read[api.SpaceUpdate](w, r)
	if err != nil {
		return err
	}
	var o space
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		// The lock keeps the owner the same until the change is made.
		if _, err := tx.Exec(r.Context(), "SELECT FROM spaces WHERE id = $1 FOR UPDATE", id); err != nil {
			return err
		}
		if _, err := access.Require(r.Context(), tx, u.ID, id, access.Administer, errMissing); err != nil {
			return err
		}
		if err := checkUpdate(r.Context(), tx, id, &body); err != nil {
			return err
		}
		var err error
		o, err = s.scan(r, tx.QueryRow(r.Context(), `UPDATE spaces s SET name = coalesce($2, name), description = coalesce($3, description),
			status = coalesce($4, status), owner_id = coalesce($5::uuid, owner_id),
			homepage_id = coalesce($6::text::bigint, homepage_id) WHERE id = $1 RETURNING `+columns,
			id, body.Name, body.Description, body.Status, body.SpaceOwnerId, body.HomepageId))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, o.Space)
	return nil
}

func checkUpdate(ctx context.Context, tx pgx.Tx, id int64, body *api.SpaceUpdate) error {
	problems := map[string]string{}
	if body.Name != nil {
		*body.Name = checkName(*body.Name, problems)
	}
	if body.Description != nil {
		checkDescription(*body.Description, problems)
	}
	if body.Status != nil && *body.Status != "current" && *body.Status != "archived" {
		problems["status"] = "It must be current or archived."
	}
	if body.HomepageId != nil {
		var found bool
		page, _ := httpapi.ParseID(*body.HomepageId)
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pages WHERE id = $1 AND space_id = $2 AND status = 'current')", page, id).Scan(&found)
		if err != nil {
			return err
		}
		if !found {
			problems["homepageId"] = "Choose a page in this space."
		}
	}
	if body.SpaceOwnerId != nil {
		var active bool
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM users WHERE replace(id::text, '-', '') = $1 AND active)", *body.SpaceOwnerId).Scan(&active)
		if err != nil {
			return err
		}
		if !active {
			problems["spaceOwnerId"] = "Choose someone with an active account."
		}
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	return nil
}

func (s *Service) find(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	text, limit := q.Text("query"), q.Int("limit", 25, 1, 100)
	if utf8.RuneCountInString(text) > 200 {
		q.Wrong("query", "It can have at most 200 characters.")
	}
	if err := q.Err(); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id::text, key, name FROM spaces WHERE id IN (SELECT spaces_allowing($1, 'view'))
		AND (strpos(lower(name), lower($2)) > 0 OR strpos(lower(key), lower($2)) = 1) ORDER BY lower(name), id LIMIT $3`, u.ID, text, limit)
	if err != nil {
		return err
	}
	type name struct {
		ID   string `json:"id"`
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[name])
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"results": found})
	return nil
}
