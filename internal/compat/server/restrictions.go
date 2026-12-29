package server

import (
	"context"
	"net/http"

	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

var restrictionExpandable = []string{
	"user", "group",
	"restrictions.user", "restrictions.group",
	"read.restrictions.user", "read.restrictions.group",
	"update.restrictions.user", "update.restrictions.group",
}

func makeRestriction(r *http.Request, base string, pageID int64, op api.RestRestrictionOperation, users []api.RestUser, groups []api.RestGroup) api.RestRestriction {
	if users == nil {
		users = []api.RestUser{}
	}
	if groups == nil {
		groups = []api.RestGroup{}
	}
	self := base + "/wiki/rest/api/content/" + text(pageID) + "/restriction/byOperation/" + string(op)
	none := ""
	links := api.RestLinks{Base: &base, Context: &none, Self: &self}
	out := api.RestRestriction{
		Operation:       op,
		UnderscoreLinks: &links,
	}
	out.Restrictions.User = &api.RestUsers{Results: users, Start: 0, Limit: max(25, len(users)), Size: len(users)}
	out.Restrictions.Group = &api.RestGroups{Results: groups, Start: 0, Limit: max(25, len(groups)), Size: len(groups)}
	return out
}

func (s *Service) loadRestrictionsByOp(ctx context.Context, r *http.Request, u auth.User, pageID int64) (api.RestRestrictionsByOperation, error) {
	var level string
	if err := s.DB.QueryRow(ctx, "SELECT restriction FROM pages WHERE id = $1", pageID).Scan(&level); err != nil {
		return api.RestRestrictionsByOperation{}, err
	}
	var readUsers, updateUsers []api.RestUser
	var readGroups, updateGroups []api.RestGroup
	if level != "none" {
		rows, err := s.DB.Query(ctx, `SELECT CASE WHEN r.user_id IS NULL THEN 'group' ELSE 'person' END,
			coalesce(replace(r.user_id::text, '-', ''), r.group_id::text),
			coalesce(u.name, g.name), coalesce(u.email, ''), r.can_edit
			FROM page_restrictions r
			LEFT JOIN users u ON u.id = r.user_id
			LEFT JOIN groups g ON g.id = r.group_id
			WHERE r.page_id = $1 ORDER BY r.id`, pageID)
		if err != nil {
			return api.RestRestrictionsByOperation{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var kind, id, name, email string
			var canEdit bool
			if err := rows.Scan(&kind, &id, &name, &email, &canEdit); err != nil {
				return api.RestRestrictionsByOperation{}, err
			}
			if kind == "person" {
				person := restUser(id, name, email, u)
				if level == "view" {
					readUsers = append(readUsers, person)
				}
				if level == "edit" || canEdit {
					updateUsers = append(updateUsers, person)
				}
			} else {
				grp := api.RestGroup{Type: "group", Id: id, Name: name}
				if level == "view" {
					readGroups = append(readGroups, grp)
				}
				if level == "edit" || canEdit {
					updateGroups = append(updateGroups, grp)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return api.RestRestrictionsByOperation{}, err
		}
	}
	base := s.Origin(r)
	links := s.listLinks(r, "/wiki/rest/api/content/"+text(pageID)+"/restriction/byOperation", nil)
	return api.RestRestrictionsByOperation{
		Read:            makeRestriction(r, base, pageID, "read", readUsers, readGroups),
		Update:          makeRestriction(r, base, pageID, "update", updateUsers, updateGroups),
		UnderscoreLinks: &links,
	}, nil
}

func (s *Service) listRestrictions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	parseExpand(q, restrictionExpandable)
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	}
	byOp, err := s.loadRestrictionsByOp(r.Context(), r, u, id)
	if err != nil {
		return err
	}
	all := []api.RestRestriction{byOp.Read, byOp.Update}
	var results []api.RestRestriction
	var next *string
	if start < len(all) {
		end := min(start+limit, len(all))
		results = all[start:end]
		if end < len(all) {
			n := nextOffset(r, start, limit)
			next = &n
		}
	} else {
		results = []api.RestRestriction{}
	}
	httpapi.JSON(w, http.StatusOK, api.RestRestrictions{
		Results:         results,
		Start:           start,
		Limit:           limit,
		Size:            len(results),
		UnderscoreLinks: s.listLinks(r, "/wiki/rest/api/content/"+text(id)+"/restriction", next),
	})
	return nil
}

func (s *Service) getRestrictionsByOp(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	parseExpand(q, restrictionExpandable)
	if err := q.Err(); err != nil {
		return err
	}
	if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	}
	byOp, err := s.loadRestrictionsByOp(r.Context(), r, u, id)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, byOp)
	return nil
}
