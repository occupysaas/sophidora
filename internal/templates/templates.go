// Package templates keeps texts that new pages can start from. Each belongs to a
// space, or to the whole server.
package templates

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
	"github.com/occupysaas/sophidora/internal/storageformat"
)

const (
	maxName = 200
	maxBody = 20 << 20
	// most is how many a space or the server can have. Lists have all of them.
	most = 100
)

var (
	errMissing = httpapi.Fail(http.StatusNotFound, "The template was not found.")
	errSpace   = httpapi.Fail(http.StatusNotFound, "The space was not found.")
	errOld     = httpapi.Fail(http.StatusConflict, "Someone else changed the template first.")
)

// Service answers the operations on templates.
type Service struct {
	DB *pgxpool.Pool
}

func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/templates", accounts.Require(s.list))
	mux.HandleFunc("POST "+auth.Path+"/templates", accounts.Require(s.create))
	mux.HandleFunc("GET "+auth.Path+"/templates/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+auth.Path+"/templates/{id}", accounts.Require(s.update))
	mux.HandleFunc("DELETE "+auth.Path+"/templates/{id}", accounts.Require(s.delete))
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// mayChange is for those of a space, or without one, of the server. It fails with
// missing if the person can't see the space. Everyone sees those of the server.
func mayChange(ctx context.Context, db querier, u auth.User, space *int64, missing error) (bool, error) {
	if space == nil {
		return u.Administrator, nil
	}
	rights, err := access.Require(ctx, db, u.ID, *space, access.View, missing)
	return rights.Has(access.Administer), err
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	var space *int64
	if ids := q.IDs("spaceId", 1); len(ids) > 0 {
		space = &ids[0]
	}
	if err := q.Err(); err != nil {
		return err
	}
	may, err := mayChange(r.Context(), s.DB, u, space, errSpace)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, name FROM templates WHERE space_id IS NOT DISTINCT FROM $1 ORDER BY lower(name), id", space)
	if err != nil {
		return err
	}
	results, err := pgx.AppendRows([]api.TemplateName{}, rows, pgx.RowToStructByPos[api.TemplateName])
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.TemplateList{Results: results, CanChange: may})
	return nil
}

type template struct {
	id, name string
	space    *int64
	version  int
	document []byte
	may      bool
}

func find(ctx context.Context, db querier, u auth.User, id int64, lock string) (t template, err error) {
	rows, err := db.Query(ctx, "SELECT id::text, name, space_id, version, document FROM templates WHERE id = $1"+lock, id)
	if err != nil {
		return t, err
	}
	t, err = pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (t template, err error) {
		return t, row.Scan(&t.id, &t.name, &t.space, &t.version, &t.document)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return t, errMissing
	}
	if err != nil {
		return t, err
	}
	t.may, err = mayChange(ctx, db, u, t.space, errMissing)
	return t, err
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request, u auth.User, status int, id int64) error {
	t, err := find(r.Context(), s.DB, u, id, "")
	if err != nil {
		return err
	}
	// It is on no page.
	document, err := pages.WithContent(r.Context(), s.DB, u.ID, 0, t.document)
	if err != nil {
		return err
	}
	httpapi.JSON(w, status, struct {
		ID       string          `json:"id"`
		Name     string          `json:"name"`
		Version  int             `json:"version"`
		Document json.RawMessage `json:"document"`
	}{t.id, t.name, t.version, document})
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, id)
}

type change struct {
	SpaceID  *string
	BasedOn  int
	Name     string
	Document *storageformat.Node
}

// read also gives the document as it is stored.
func read(w http.ResponseWriter, r *http.Request) (body change, space *int64, document string, err error) {
	if body, err = httpapi.ReadUpTo[change](w, r, maxBody); err != nil {
		return body, nil, "", err
	}
	problems := map[string]string{}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || utf8.RuneCountInString(body.Name) > maxName {
		problems["name"] = "It must have 1 to 200 characters."
	}
	if body.SpaceID != nil {
		id, ok := httpapi.ParseID(*body.SpaceID)
		if space = &id; !ok {
			problems["spaceId"] = "It must be a number."
		}
	}
	pages.CheckDocument(body.Document, problems)
	if len(problems) > 0 {
		return body, nil, "", httpapi.Invalid(problems)
	}
	data, err := json.Marshal(body.Document)
	return body, space, string(data), err
}

func nameTaken(err error) error {
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.ConstraintName == "templates_name" {
		return httpapi.Invalid(map[string]string{"name": "Another template has this name."})
	}
	return err
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	body, space, document, err := read(w, r)
	if err != nil {
		return err
	}
	may, err := mayChange(r.Context(), s.DB, u, space, errSpace)
	if err != nil {
		return err
	}
	if !may {
		return refused(space)
	}
	var id int64
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		// One at a time, so that two can't be the last one together.
		if _, err := tx.Exec(r.Context(), "LOCK TABLE templates IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(r.Context(), "SELECT count(*) FROM templates WHERE space_id IS NOT DISTINCT FROM $1", space).Scan(&count); err != nil {
			return err
		}
		if count >= most {
			return httpapi.Fail(http.StatusBadRequest, "There can be at most 100 templates. Delete one first.")
		}
		return tx.QueryRow(r.Context(), "INSERT INTO templates (space_id, name, document) VALUES ($1, $2, $3::text::jsonb) RETURNING id", space, body.Name, document).Scan(&id)
	})
	if err != nil {
		return nameTaken(err)
	}
	return s.answer(w, r, u, http.StatusCreated, id)
}

func refused(space *int64) error {
	if space == nil {
		return httpapi.Fail(http.StatusForbidden, "Only server administrators can do this.")
	}
	return access.ErrRefused
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	body, _, document, err := read(w, r)
	if err != nil {
		return err
	}
	err = s.change(r, u, id, func(tx pgx.Tx, t template) error {
		if t.version != body.BasedOn {
			return errOld
		}
		_, err := tx.Exec(r.Context(), "UPDATE templates SET name = $2, document = $3::text::jsonb, version = version + 1 WHERE id = $1", id, body.Name, document)
		return err
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, id)
}

func (s *Service) change(r *http.Request, u auth.User, id int64, do func(pgx.Tx, template) error) error {
	return nameTaken(pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		t, err := find(r.Context(), tx, u, id, " FOR UPDATE")
		if err != nil {
			return err
		}
		if !t.may {
			return refused(t.space)
		}
		return do(tx, t)
	}))
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	err = s.change(r, u, id, func(tx pgx.Tx, _ template) error {
		_, err := tx.Exec(r.Context(), "DELETE FROM templates WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
