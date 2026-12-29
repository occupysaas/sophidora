package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/spaces"
)

var spaceExpandable = []string{"description", "description.plain", "homepage", "operations"}

type spaceRow struct {
	id          int64
	key         string
	name        string
	description string
	kind        string
	status      string
	homepageID  *int64
}

const spaceColumns = `s.id, s.key, s.name, s.description, s.type, s.status, s.homepage_id`

func scanSpace(row pgx.Row) (spaceRow, error) {
	var o spaceRow
	err := row.Scan(&o.id, &o.key, &o.name, &o.description, &o.kind, &o.status, &o.homepageID)
	return o, err
}

func (s *Service) buildSpace(ctx context.Context, r *http.Request, u auth.User, o spaceRow, exp map[string]bool) (api.RestSpace, error) {
	id := o.id
	base, none := s.Origin(r), ""
	webui := "/spaces/" + url.PathEscape(o.key)
	self := base + "/wiki/rest/api/space/" + url.PathEscape(o.key)
	out := api.RestSpace{
		Id:     &id,
		Key:    o.key,
		Name:   o.name,
		Type:   o.kind,
		Status: o.status,
		UnderscoreLinks: api.RestLinks{
			Base:    &base,
			Context: &none,
			Self:    &self,
			Webui:   &webui,
		},
	}
	if hasAny(exp, "description", "description.plain") {
		out.Description = &api.RestSpaceDescription{
			Plain: &struct {
				Representation api.RestSpaceDescriptionPlainRepresentation `json:"representation"`
				Value          string                                      `json:"value"`
			}{
				Representation: "plain",
				Value:          o.description,
			},
		}
	}
	if exp["homepage"] && o.homepageID != nil {
		p, err := s.findPage(ctx, u.ID, *o.homepageID, 0, false)
		if err != nil && err != errMissingPage {
			return out, err
		}
		if p != nil {
			home, err := s.buildContent(ctx, r, u, p, nil)
			if err != nil {
				return out, err
			}
			out.Homepage = &home
		}
	}
	if exp["operations"] {
		rights, err := access.In(ctx, s.DB, u.ID, o.id)
		if err != nil {
			return out, err
		}
		ops := spaceOperations(rights)
		out.Operations = &ops
	}
	return out, nil
}

func spaceOperations(rights access.Rights) []api.RestOperation {
	ops := []api.RestOperation{}
	if rights.Has(access.View) {
		ops = append(ops,
			api.RestOperation{Operation: "read", TargetType: "space"},
			api.RestOperation{Operation: "read", TargetType: "page"},
		)
	}
	if rights.Has(access.Create) {
		ops = append(ops, api.RestOperation{Operation: "create", TargetType: "page"})
	}
	if rights.Has(access.Edit) {
		ops = append(ops,
			api.RestOperation{Operation: "update", TargetType: "page"},
			api.RestOperation{Operation: "create", TargetType: "attachment"},
		)
	}
	if rights.Has(access.Delete) {
		ops = append(ops, api.RestOperation{Operation: "delete", TargetType: "page"})
	}
	if rights.Has(access.Comment) {
		ops = append(ops, api.RestOperation{Operation: "create", TargetType: "comment"})
	}
	if rights.Has(access.Administer) {
		ops = append(ops, api.RestOperation{Operation: "administer", TargetType: "space"})
	}
	return ops
}

func (s *Service) listSpaces(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	keys := q.List("spaceKey", 250)
	kind := q.OneOf("type", "global", "personal")
	status := q.OneOf("status", "current", "archived")
	exp := parseExpand(q, spaceExpandable)
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT `+spaceColumns+` FROM spaces s
		WHERE s.id IN (SELECT spaces_allowing($1, 'view'))
		AND ($2::text[] IS NULL OR lower(s.key) IN (SELECT lower(k) FROM unnest($2::text[]) k))
		AND ($3 = '' OR s.type = $3) AND ($4 = '' OR s.status = $4)
		ORDER BY s.id ASC LIMIT $5 OFFSET $6`, u.ID, keys, kind, status, limit+1, start)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (spaceRow, error) { return scanSpace(row) })
	if err != nil {
		return err
	}
	var next *string
	if len(found) > limit {
		found = found[:limit]
		n := nextOffset(r, start, limit)
		next = &n
	}
	results := make([]api.RestSpace, 0, len(found))
	for _, o := range found {
		item, err := s.buildSpace(r.Context(), r, u, o, exp)
		if err != nil {
			return err
		}
		results = append(results, item)
	}
	httpapi.JSON(w, http.StatusOK, api.RestSpaces{
		Results:         results,
		Start:           start,
		Limit:           limit,
		Size:            len(results),
		UnderscoreLinks: s.listLinks(r, "/wiki/rest/api/space", next),
	})
	return nil
}

func (s *Service) createSpace(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	body, err := httpapi.ReadKnown[api.RestSpaceCreate](w, r)
	if err != nil {
		return err
	}
	desc := ""
	if body.Description != nil && body.Description.Plain != nil {
		if body.Description.Plain.Representation != nil && *body.Description.Plain.Representation != "plain" {
			return httpapi.Invalid(map[string]string{"description": "Send it as plain text."})
		}
		if body.Description.Plain.Value != nil {
			desc = *body.Description.Plain.Value
		}
	}
	id, err := spaces.Create(r.Context(), s.DB, u, body.Key, body.Name, desc, false)
	if err != nil {
		return err
	}
	o, err := scanSpace(s.DB.QueryRow(r.Context(), "SELECT "+spaceColumns+" FROM spaces s WHERE s.id = $1", id))
	if err != nil {
		return err
	}
	out, err := s.buildSpace(r.Context(), r, u, o, map[string]bool{"description.plain": true, "homepage": true})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) spaceByKey(ctx context.Context, userID, key string) (spaceRow, error) {
	o, err := scanSpace(s.DB.QueryRow(ctx, `SELECT `+spaceColumns+` FROM spaces s
		WHERE lower(s.key) = lower($2) AND s.id IN (SELECT spaces_allowing($1, 'view'))`, userID, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return o, errMissingSpace
	}
	return o, err
}

func (s *Service) getSpace(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key := r.PathValue("spaceKey")
	q := httpapi.ReadQuery(r)
	exp := parseExpand(q, spaceExpandable)
	if err := q.Err(); err != nil {
		return err
	}
	o, err := s.spaceByKey(r.Context(), u.ID, key)
	if err != nil {
		return err
	}
	out, err := s.buildSpace(r.Context(), r, u, o, exp)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) getSpaceContent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	key := r.PathValue("spaceKey")
	q := httpapi.ReadQuery(r)
	depth := q.OneOf("depth", "all", "root")
	exp := parseExpand(q, contentExpandable)
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	o, err := s.spaceByKey(r.Context(), u.ID, key)
	if err != nil {
		return err
	}
	wantDoc := hasAny(exp, "body", "body.storage")
	rows, err := s.DB.Query(r.Context(), pageSelect(wantDoc)+pageFrom+"p.version"+pageJoins+`
		WHERE`+access.VisiblePage+` AND p.space_id = $2 AND p.status = 'current' AND (NOT $3 OR p.parent_id IS NULL)
		ORDER BY p.id ASC LIMIT $4 OFFSET $5`, u.ID, o.id, depth == "root", limit+1, start)
	if err != nil {
		return err
	}
	pageList, err := s.collectPages(r.Context(), r, u, rows, wantDoc, start, limit, exp)
	if err != nil {
		return err
	}
	selfPath := "/wiki/rest/api/space/" + url.PathEscape(o.key) + "/content"
	httpapi.JSON(w, http.StatusOK, api.RestSpaceContent{
		Page:            pageList,
		UnderscoreLinks: s.listLinks(r, selfPath, nil),
	})
	return nil
}
