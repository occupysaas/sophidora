package access

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
)

// Service answers the operations on permissions and groups.
type Service struct {
	DB *pgxpool.Pool
	// Origin is the site's address as the client sees it, without a final slash.
	Origin func(*http.Request) string
}

// Routes adds the operations.
func (s *Service) Routes(mux *http.ServeMux, accounts *auth.Service) {
	mux.HandleFunc("GET "+auth.Path+"/spaces/{id}/rights", accounts.Require(s.rights))
	mux.HandleFunc("GET "+auth.Path+"/spaces/{id}/permissions", accounts.Require(s.permissions))
	mux.HandleFunc("PUT "+auth.Path+"/spaces/{id}/permissions", accounts.Require(s.setPermission))
	mux.HandleFunc("GET "+auth.Path+"/groups", accounts.Require(s.groups))
	mux.HandleFunc("POST "+auth.Path+"/groups", accounts.Require(Administrators(s.createGroup)))
	mux.HandleFunc("PUT "+auth.Path+"/groups/{id}", accounts.Require(Administrators(s.renameGroup)))
	mux.HandleFunc("DELETE "+auth.Path+"/groups/{id}", accounts.Require(Administrators(s.deleteGroup)))
	mux.HandleFunc("GET "+auth.Path+"/groups/{id}/members", accounts.Require(Administrators(s.members)))
	mux.HandleFunc("PUT "+auth.Path+"/groups/{id}/members/{person}", accounts.Require(Administrators(s.addMember)))
	mux.HandleFunc("DELETE "+auth.Path+"/groups/{id}/members/{person}", accounts.Require(Administrators(s.removeMember)))
}

var errSpace = httpapi.Fail(http.StatusNotFound, "The space was not found.")

func (s *Service) rights(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	rights, err := Require(r.Context(), s.DB, u.ID, id, View, errSpace)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.SpaceRights{Rights: shown(rights)})
	return nil
}

func shown(rights []Right) []api.SpaceRight {
	out := make([]api.SpaceRight, len(rights))
	for i, right := range rights {
		out[i] = api.SpaceRight(right)
	}
	return out
}

func (s *Service) permissions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	limit, after := q.Int("limit", 50, 1, 100), q.Cursor("id")
	if err := q.Err(); err != nil {
		return err
	}
	if _, err := Require(r.Context(), s.DB, u.ID, id, Administer, errSpace); err != nil {
		return err
	}
	start := int64(0)
	if after != nil {
		start = after.ID
	}
	rows, err := s.DB.Query(r.Context(), `SELECT p.id, CASE WHEN p.user_id IS NOT NULL THEN 'person' WHEN p.group_id IS NOT NULL THEN 'group' ELSE 'everyone' END,
		coalesce(replace(p.user_id::text, '-', ''), p.group_id::text), coalesce(u.name, g.name, ''), p.allows
		FROM space_permissions p LEFT JOIN users u ON u.id = p.user_id LEFT JOIN groups g ON g.id = p.group_id
		WHERE p.space_id = $1 AND p.id > $2 ORDER BY p.id LIMIT $3`, id, start, limit+1)
	if err != nil {
		return err
	}
	var ids []int64
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.SpacePermission, err error) {
		var own int64
		var allows []Right
		err = row.Scan(&own, &p.Kind, &p.Id, &p.Name, &allows)
		ids, p.Allows = append(ids, own), shown(allows)
		return p, err
	})
	if err != nil {
		return err
	}
	base := s.Origin(r)
	answer := api.SpacePermissions{Results: found, UnderscoreLinks: api.ListLinks{Base: &base}}
	if len(found) > limit {
		answer.Results = found[:limit]
		next := q.Next(w, r, httpapi.Cursor{Sort: "id", ID: ids[limit-1]})
		answer.UnderscoreLinks.Next = &next
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

// setPermission replaces what one person, one group or everyone may do. So two
// people who change different ones at once don't undo each other's change.
func (s *Service) setPermission(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	body, err := httpapi.Read[api.SpacePermissionUpdate](w, r)
	if err != nil {
		return err
	}
	allows := make([]Right, 0, len(all))
	problems := map[string]string{}
	for _, right := range body.Allows {
		if !slices.Contains(all, Right(right)) {
			problems["allows"] = "There is no such permission."
		}
	}
	for _, right := range all {
		// Whoever may do anything also has to see the space.
		if slices.Contains(body.Allows, api.SpaceRight(right)) || right == View && len(body.Allows) > 0 {
			allows = append(allows, right)
		}
	}
	var person *string
	var group *int64
	switch given := ""; body.Kind {
	case "everyone":
		if body.Id != nil {
			problems["id"] = "Leave it out for everyone."
		}
	case "person", "group":
		if body.Id != nil {
			given = *body.Id
		}
		if body.Kind == "person" {
			person = &given
		} else {
			n, _ := httpapi.ParseID(given)
			group = &n
		}
	default:
		problems["kind"] = "It must be person, group or everyone."
	}
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if _, err := Require(r.Context(), tx, u.ID, id, Administer, errSpace); err != nil {
			return err
		}
		if len(allows) == 0 {
			_, err := tx.Exec(r.Context(), `DELETE FROM space_permissions WHERE space_id = $1
				AND replace(user_id::text, '-', '') IS NOT DISTINCT FROM $2::text AND group_id IS NOT DISTINCT FROM $3::bigint`, id, person, group)
			return err
		}
		done, err := tx.Exec(r.Context(), `INSERT INTO space_permissions (space_id, user_id, group_id, allows)
			SELECT $1, u.id, g.id, $4 FROM (SELECT) one
			LEFT JOIN users u ON replace(u.id::text, '-', '') = $2::text AND u.active LEFT JOIN groups g ON g.id = $3::bigint
			WHERE ($2::text IS NULL OR u.id IS NOT NULL) AND ($3::bigint IS NULL OR g.id IS NOT NULL)
			ON CONFLICT (space_id, user_id, group_id) DO UPDATE SET allows = excluded.allows`, id, person, group, allows)
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return httpapi.Invalid(map[string]string{"id": "Choose an active person or a group that exists."})
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func text(id int64) string { return strconv.FormatInt(id, 10) }
