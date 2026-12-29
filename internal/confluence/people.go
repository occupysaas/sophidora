package confluence

import (
	"context"
	"net/http"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

// Service answers the operations on what was imported. All are for administrators.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
	Folder Folder
	// UploadLimit is the largest export that can be uploaded, in bytes. 0 turns that off.
	UploadLimit int64
}

// Routes adds the operations.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/imported-people", accounts.Require(access.Administrators(s.people)))
	mux.HandleFunc("PUT "+auth.Path+"/imported-people/{person}", accounts.Require(access.Administrators(s.match)))
	mux.HandleFunc("POST "+auth.Path+"/imported-people/match", accounts.Require(access.Administrators(s.matchAll)))
	mux.HandleFunc("GET "+auth.Path+"/imports", accounts.Require(access.Administrators(s.imports)))
	mux.HandleFunc("POST "+auth.Path+"/imports", accounts.Require(access.Administrators(s.start)))
	mux.HandleFunc("POST "+auth.Path+"/imports/stop", accounts.Require(access.Administrators(s.stop)))
	mux.HandleFunc("POST "+auth.Path+"/imports/files", accounts.Require(access.Administrators(s.addExport)))
	mux.HandleFunc("DELETE "+auth.Path+"/imports/files/{name}", accounts.Require(access.Administrators(s.deleteExport)))
}

// waiting are the people from exports who have no account here, and an account
// with the same address, if there is one. Nobody can say who "Unknown person" is.
const waiting = ` FROM imported_people i JOIN users u ON u.id = i.user_id AND u.email IS NULL
	LEFT JOIN users a ON i.email <> '' AND a.email = lower(i.email) AND a.active WHERE i.source_key <> ''`

func (s *Service) people(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	q := httpapi.ReadQuery(r)
	search, limit, after := q.Text("query"), q.Int("limit", 50, 1, 100), q.Cursor("name")
	if utf8.RuneCountInString(search) > maxName {
		q.Wrong("query", "It can have at most 200 characters.")
	}
	if err := q.Err(); err != nil {
		return err
	}
	start := ""
	if after != nil {
		start = after.Value
	}
	rows, err := s.DB.Query(r.Context(), `SELECT * FROM (
			SELECT replace(u.id::text, '-', '') AS id, u.name, i.email, (SELECT count(*) FROM page_versions v WHERE v.author_id = u.id),
				replace(a.id::text, '-', ''), a.name, lower(u.name) || ' ' || u.id AS place`+waiting+` AND strpos(lower(u.name || ' ' || i.email), lower($1)) > 0) found
		WHERE NOT $2 OR place > $3 ORDER BY place LIMIT $4`, search, after != nil, start, limit+1)
	if err != nil {
		return err
	}
	var places []string
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.ImportedPerson, err error) {
		var id, name *string
		var place string
		err = row.Scan(&p.Id, &p.Name, &p.Email, &p.Versions, &id, &name, &place)
		if id != nil {
			p.SameEmail = &api.Person{Id: *id, Name: *name}
		}
		places = append(places, place)
		return p, err
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.ImportedPeople{Results: found, UnderscoreLinks: api.ListLinks{Base: &base}}
	if len(found) > limit {
		answer.Results = found[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: "name", Value: places[limit-1]})
		answer.UnderscoreLinks.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// begin runs do while no import runs, which could use someone who goes away.
func (s *Service) begin(ctx context.Context, do func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var free bool
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", importLock).Scan(&free); err != nil {
			return err
		}
		if !free {
			return httpapi.Fail(http.StatusConflict, "An import is running. Try again when it is done.")
		}
		return do(tx)
	})
}

func (s *Service) match(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	body, err := httpapi.Read[api.PersonMatch](w, r)
	if err != nil {
		return err
	}
	err = s.begin(r.Context(), func(tx pgx.Tx) error {
		var from, to *string
		err := tx.QueryRow(r.Context(), `SELECT (SELECT u.id::text`+waiting+` AND replace(u.id::text, '-', '') = $1),
			(SELECT id::text FROM users WHERE replace(id::text, '-', '') = $2 AND active)`, r.PathValue("person"), body.AccountId).Scan(&from, &to)
		switch {
		case err != nil:
			return err
		case from == nil:
			return httpapi.Fail(http.StatusNotFound, "There is no such person from an import who still needs an account.")
		case to == nil:
			return httpapi.Invalid(map[string]string{"accountId": "Choose someone with an active account."})
		}
		return become(r.Context(), tx, *from, *to)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) matchAll(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	var answer api.PeopleMatched
	err := s.begin(r.Context(), func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), "SELECT u.id::text, a.id::text"+waiting+" AND a.id IS NOT NULL")
		if err != nil {
			return err
		}
		pairs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p [2]string, err error) {
			return p, row.Scan(&p[0], &p[1])
		})
		if err != nil {
			return err
		}
		for _, p := range pairs {
			if err := become(r.Context(), tx, p[0], p[1]); err != nil {
				return err
			}
		}
		answer.Matched = len(pairs)
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// become gives an account all that belongs to someone from an import, who is
// gone then. Every column that names a person of an import has to be here:
// TestMatchingKnowsEveryColumn has the list.
func become(ctx context.Context, tx pgx.Tx, from, to string) error {
	for _, sql := range []string{
		"UPDATE spaces SET author_id = $2 WHERE author_id = $1",
		"UPDATE spaces SET owner_id = $2 WHERE owner_id = $1",
		"UPDATE pages SET author_id = $2 WHERE author_id = $1",
		"UPDATE pages SET owner_id = $2 WHERE owner_id = $1",
		"UPDATE page_versions SET author_id = $2 WHERE author_id = $1",
		"UPDATE attachment_versions SET author_id = $2 WHERE author_id = $1",
		"UPDATE page_properties SET author_id = $2 WHERE author_id = $1",
		"UPDATE comments SET author_id = $2 WHERE author_id = $1",
		"UPDATE comments SET resolver_id = $2 WHERE resolver_id = $1",
		"UPDATE imported_people SET user_id = $2 WHERE user_id = $1",
		// They can be in the same list twice. Then both count.
		`INSERT INTO space_permissions AS p (space_id, user_id, allows) SELECT space_id, $2, allows FROM space_permissions WHERE user_id = $1
			ON CONFLICT (space_id, user_id, group_id) DO UPDATE SET allows = all_rights(p.allows, excluded.allows)`,
		`INSERT INTO page_restrictions AS r (page_id, user_id, can_edit) SELECT page_id, $2, can_edit FROM page_restrictions WHERE user_id = $1
			ON CONFLICT (page_id, user_id, group_id) DO UPDATE SET can_edit = r.can_edit OR excluded.can_edit`,
	} {
		if _, err := tx.Exec(ctx, sql, from, to); err != nil {
			return err
		}
	}
	// This also removes their old lines in both lists.
	_, err := tx.Exec(ctx, "DELETE FROM users WHERE id = $1 AND email IS NULL", from)
	return err
}
