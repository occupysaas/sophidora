package access

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

const maxName = 200

var errGroup = httpapi.Fail(http.StatusNotFound, "The group was not found.")

type handler = func(http.ResponseWriter, *http.Request, auth.User) error

// Administrators refuses everyone else.
func Administrators(next handler) handler {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if !u.Administrator {
			return httpapi.Fail(http.StatusForbidden, "Only an administrator can do this.")
		}
		return next(w, r, u)
	}
}

// groups lists their names. Everyone who shares a space needs them to choose from.
func (s *Service) groups(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	q := httpapi.ReadQuery(r)
	search, limit, after := q.Text("query"), q.Int("limit", 50, 1, 100), q.Cursor("name")
	if utf8.RuneCountInString(search) > maxName {
		q.Wrong("query", "It can have at most 200 characters.")
	}
	if err := q.Err(); err != nil {
		return err
	}
	start := after
	if start == nil {
		start = &httpapi.Cursor{}
	}
	rows, err := s.DB.Query(r.Context(), `SELECT id, name, lower(name) FROM groups WHERE strpos(lower(name), lower($1)) > 0
		AND (NOT $2 OR (lower(name), id) > ($3, $4::bigint)) ORDER BY lower(name), id LIMIT $5`, search, after != nil, start.Value, start.ID, limit+1)
	if err != nil {
		return err
	}
	var cursors []httpapi.Cursor
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.Group, err error) {
		c := httpapi.Cursor{Sort: "name"}
		err = row.Scan(&c.ID, &g.Name, &c.Value)
		g.Id, cursors = text(c.ID), append(cursors, c)
		return g, err
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.Groups{Results: found, UnderscoreLinks: api.ListLinks{Base: &base}}
	if len(found) > limit {
		answer.Results = found[:limit]
		next := q.Next(w, r, cursors[limit-1])
		answer.UnderscoreLinks.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func readName(w http.ResponseWriter, r *http.Request) (string, error) {
	body, err := httpapi.Read[api.GroupName](w, r)
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || utf8.RuneCountInString(name) > maxName {
		return "", httpapi.Invalid(map[string]string{"name": "Enter a name of up to 200 characters."})
	}
	return name, nil
}

func nameTaken(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "groups_name" {
		return httpapi.Invalid(map[string]string{"name": "Another group has this name."})
	}
	return err
}

func (s *Service) createGroup(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	name, err := readName(w, r)
	if err != nil {
		return err
	}
	var id int64
	if err := s.DB.QueryRow(r.Context(), "INSERT INTO groups (name) VALUES ($1) RETURNING id", name).Scan(&id); err != nil {
		return nameTaken(err)
	}
	httpapi.JSON(w, http.StatusCreated, api.Group{Id: text(id), Name: name})
	return nil
}

func (s *Service) renameGroup(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	name, err := readName(w, r)
	if err != nil {
		return err
	}
	done, err := s.DB.Exec(r.Context(), "UPDATE groups SET name = $2 WHERE id = $1", id, name)
	if err != nil {
		return nameTaken(err)
	}
	if done.RowsAffected() == 0 {
		return errGroup
	}
	httpapi.JSON(w, http.StatusOK, api.Group{Id: text(id), Name: name})
	return nil
}

func (s *Service) deleteGroup(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	done, err := s.DB.Exec(r.Context(), "DELETE FROM groups WHERE id = $1", id)
	if err != nil {
		return err
	}
	if done.RowsAffected() == 0 {
		return errGroup
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) exists(r *http.Request) (int64, error) {
	id, err := httpapi.PathID(r)
	if err != nil {
		return 0, err
	}
	var found bool
	err = s.DB.QueryRow(r.Context(), "SELECT EXISTS (SELECT FROM groups WHERE id = $1)", id).Scan(&found)
	if err == nil && !found {
		err = errGroup
	}
	return id, err
}

func (s *Service) members(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	id, err := s.exists(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit, after := q.Int("limit", 50, 1, 100), q.Cursor("name")
	// The value is an id of 32 digits, then the name in lower case.
	key, name := "", ""
	if after != nil {
		if len(after.Value) < 32 {
			q.Wrong("cursor", "Use the one from the answer before.")
		} else {
			key, name = after.Value[:32], after.Value[32:]
		}
	}
	if err := q.Err(); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT * FROM (SELECT replace(u.id::text, '-', '') AS key, u.name, lower(u.name) AS low
			FROM group_members m JOIN users u ON u.id = m.user_id WHERE m.group_id = $1) all_members
		WHERE NOT $2 OR (low, key) > ($3, $4) ORDER BY low, key LIMIT $5`, id, after != nil, name, key, limit+1)
	if err != nil {
		return err
	}
	var values []string
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.Person, err error) {
		var low string
		err = row.Scan(&p.Id, &p.Name, &low)
		values = append(values, p.Id+low)
		return p, err
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.GroupMembers{Results: found, UnderscoreLinks: api.ListLinks{Base: &base}}
	if len(found) > limit {
		answer.Results = found[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: "name", Value: values[limit-1]})
		answer.UnderscoreLinks.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func (s *Service) addMember(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	id, err := s.exists(r)
	if err != nil {
		return err
	}
	var found bool
	err = s.DB.QueryRow(r.Context(), `WITH person AS (SELECT id FROM users WHERE replace(id::text, '-', '') = $2 AND active),
		added AS (INSERT INTO group_members (group_id, user_id) SELECT $1, id FROM person ON CONFLICT DO NOTHING)
		SELECT EXISTS (SELECT FROM person)`, id, r.PathValue("person")).Scan(&found)
	if err != nil {
		return err
	}
	if !found {
		return httpapi.Invalid(map[string]string{"person": "Choose someone with an active account."})
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) removeMember(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	id, err := s.exists(r)
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(r.Context(), "DELETE FROM group_members WHERE group_id = $1 AND replace(user_id::text, '-', '') = $2", id, r.PathValue("person")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
