package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

var contentExpandable = []string{
	"body", "body.storage",
	"version", "version.by",
	"space", "space.homepage", "space.description", "space.description.plain",
	"ancestors",
	"history", "history.createdBy", "history.lastUpdated", "history.previousVersion", "history.nextVersion",
	"children", "children.page", "children.attachment",
	"metadata", "metadata.labels",
	"restrictions", "restrictions.read", "restrictions.update",
	"restrictions.read.restrictions.user", "restrictions.read.restrictions.group",
	"restrictions.update.restrictions.user", "restrictions.update.restrictions.group",
}

type pageRow struct {
	id, space       int64
	parent          *int64
	status          string
	latest          int
	created         time.Time
	title           string
	versionNumber   int
	versionWhen     time.Time
	versionMessage  string
	versionMinor    bool
	versionAuthorID string
	versionAuthor   string
	versionEmail    string
	spaceKey        string
	spaceName       string
	spaceDesc       string
	spaceType       string
	spaceStatus     string
	spaceHomeID     *int64
	document        []byte
}

const (
	pageCols = `p.id, p.space_id, p.parent_id, p.status, p.version, p.created_at,
		v.title, v.number, v.created_at, v.message, v.minor,
		replace(v.author_id::text, '-', ''), u.name, coalesce(u.email, ''),
		s.key, s.name, s.description, s.type, s.status, s.homepage_id`
	pageFrom = ` FROM pages p
		JOIN spaces s ON s.id = p.space_id
		JOIN page_versions v ON v.page_id = p.id AND v.number = `
	pageJoins = ` JOIN users u ON u.id = v.author_id `
)

func pageSelect(doc bool) string {
	if doc {
		return "SELECT " + pageCols + ", v.document::text"
	}
	return "SELECT " + pageCols
}

func scanPage(row pgx.Row, doc bool) (*pageRow, error) {
	var p pageRow
	to := []any{
		&p.id, &p.space, &p.parent, &p.status, &p.latest, &p.created,
		&p.title, &p.versionNumber, &p.versionWhen, &p.versionMessage, &p.versionMinor,
		&p.versionAuthorID, &p.versionAuthor, &p.versionEmail,
		&p.spaceKey, &p.spaceName, &p.spaceDesc, &p.spaceType, &p.spaceStatus, &p.spaceHomeID,
	}
	if doc {
		to = append(to, &p.document)
	}
	if err := row.Scan(to...); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) findPage(ctx context.Context, viewerID string, id int64, version int, doc bool) (*pageRow, error) {
	var row pgx.Row
	if version == 0 {
		row = s.DB.QueryRow(ctx, pageSelect(doc)+pageFrom+"p.version"+pageJoins+"WHERE p.id = $2 AND"+access.VisiblePage, viewerID, id)
	} else {
		row = s.DB.QueryRow(ctx, pageSelect(doc)+pageFrom+"$3"+pageJoins+"WHERE p.id = $2 AND"+access.VisiblePage, viewerID, id, version)
	}
	p, err := scanPage(row, doc)
	if errors.Is(err, pgx.ErrNoRows) {
		if version > 0 {
			return nil, errMissingVersion
		}
		return nil, errMissingPage
	}
	return p, err
}

func (s *Service) buildContent(ctx context.Context, r *http.Request, u auth.User, p *pageRow, exp map[string]bool) (api.RestContent, error) {
	base, none := s.Origin(r), ""
	webui := "/pages/" + text(p.id)
	self := base + "/wiki/rest/api/content/" + text(p.id)
	out := api.RestContent{
		Id:     text(p.id),
		Type:   "page",
		Status: p.status,
		Title:  p.title,
		UnderscoreLinks: api.RestLinks{
			Base:    &base,
			Context: &none,
			Self:    &self,
			Webui:   &webui,
		},
	}
	if hasAny(exp, "space", "space.homepage", "space.description", "space.description.plain") {
		spaceExp := map[string]bool{}
		if hasAny(exp, "space.description", "space.description.plain") {
			spaceExp["description.plain"] = true
		}
		if exp["space.homepage"] {
			spaceExp["homepage"] = true
		}
		sp, err := s.buildSpace(ctx, r, u, spaceRow{
			id: p.space, key: p.spaceKey, name: p.spaceName, description: p.spaceDesc,
			kind: p.spaceType, status: p.spaceStatus, homepageID: p.spaceHomeID,
		}, spaceExp)
		if err != nil {
			return out, err
		}
		out.Space = &sp
	}
	if hasAny(exp, "version", "version.by") {
		msg := p.versionMessage
		by := restUser(p.versionAuthorID, p.versionAuthor, p.versionEmail, u)
		out.Version = &api.RestVersion{
			By:        &by,
			Number:    p.versionNumber,
			When:      p.versionWhen,
			Message:   &msg,
			MinorEdit: p.versionMinor,
		}
	}
	if hasAny(exp, "body", "body.storage") && p.document != nil {
		storage, err := pages.InStorage(ctx, s.DB, u.ID, p.id, p.document)
		if err != nil {
			return out, err
		}
		out.Body = &api.RestBody{Storage: storage}
	}
	if exp["ancestors"] {
		ancestors, err := s.loadAncestors(ctx, r, u, p.id)
		if err != nil {
			return out, err
		}
		out.Ancestors = &ancestors
	}
	if hasAny(exp, "history", "history.createdBy", "history.lastUpdated", "history.previousVersion", "history.nextVersion") {
		hist, err := s.loadHistory(ctx, r, u, p.id, p.versionNumber)
		if err != nil {
			return out, err
		}
		out.History = &hist
	}
	if hasAny(exp, "children", "children.page", "children.attachment") {
		children := &api.RestContentChildren{}
		if hasAny(exp, "children", "children.page") {
			cp, err := s.loadChildPages(ctx, r, u, p.id, 0, 25, nil)
			if err != nil {
				return out, err
			}
			children.Page = &cp
		}
		if hasAny(exp, "children", "children.attachment") {
			ca, err := s.loadChildAttachments(ctx, r, u, p.id, 0, 25)
			if err != nil {
				return out, err
			}
			children.Attachment = &ca
		}
		out.Children = children
	}
	if hasAny(exp, "metadata", "metadata.labels") {
		lbls, err := s.loadLabels(ctx, r, p.id)
		if err != nil {
			return out, err
		}
		out.Metadata = &api.RestContentMetadata{Labels: &lbls}
	}
	if hasAny(exp, "restrictions", "restrictions.read", "restrictions.update",
		"restrictions.read.restrictions.user", "restrictions.read.restrictions.group",
		"restrictions.update.restrictions.user", "restrictions.update.restrictions.group") {
		restr, err := s.loadRestrictionsByOp(ctx, r, u, p.id)
		if err != nil {
			return out, err
		}
		out.Restrictions = &restr
	}
	return out, nil
}

func (s *Service) loadAncestors(ctx context.Context, r *http.Request, u auth.User, id int64) ([]api.RestContent, error) {
	rows, err := s.DB.Query(ctx, `WITH RECURSIVE up AS (
			SELECT p.id, p.parent_id, 0 AS n FROM pages p WHERE p.id = $2 AND`+access.VisiblePage+`
			UNION ALL SELECT p.id, p.parent_id, n + 1 FROM pages p JOIN up ON p.id = up.parent_id)
		SELECT `+pageCols+` FROM up JOIN pages p ON p.id = up.id
		JOIN spaces s ON s.id = p.space_id
		JOIN page_versions v ON v.page_id = p.id AND v.number = p.version
		JOIN users u ON u.id = v.author_id
		WHERE up.n > 0 ORDER BY up.n DESC`, u.ID, id)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*pageRow, error) { return scanPage(row, false) })
	if err != nil {
		return nil, err
	}
	out := make([]api.RestContent, 0, len(found))
	for _, a := range found {
		item, err := s.buildContent(ctx, r, u, a, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) loadLabels(ctx context.Context, r *http.Request, id int64) (api.RestLabels, error) {
	rows, err := s.DB.Query(ctx, "SELECT id::text, name FROM page_labels WHERE page_id = $1 ORDER BY name", id)
	if err != nil {
		return api.RestLabels{}, err
	}
	results, err := pgx.AppendRows([]api.RestLabel{}, rows, func(row pgx.CollectableRow) (api.RestLabel, error) {
		l := api.RestLabel{Prefix: "global"}
		err := row.Scan(&l.Id, &l.Name)
		l.Label = l.Name
		return l, err
	})
	if err != nil {
		return api.RestLabels{}, err
	}
	return api.RestLabels{
		Results:         results,
		Start:           0,
		Limit:           max(25, len(results)),
		Size:            len(results),
		UnderscoreLinks: s.listLinks(r, "/wiki/rest/api/content/"+text(id)+"/label", nil),
	}, nil
}

func (s *Service) loadChildAttachments(ctx context.Context, r *http.Request, u auth.User, pageID int64, start, limit int) (api.RestContents, error) {
	rows, err := s.DB.Query(ctx, `SELECT a.id, a.title, a.status, v.number, v.created_at, v.comment, f.size, f.media_type
		FROM attachments a JOIN pages p ON p.id = a.page_id
		JOIN attachment_versions v ON v.attachment_id = a.id AND v.number = a.version
		JOIN stored_files f ON f.id = v.file_id
		WHERE`+access.VisiblePage+` AND a.page_id = $2 AND a.status = 'current'
		ORDER BY a.created_at, a.id LIMIT $3 OFFSET $4`, u.ID, pageID, limit+1, start)
	if err != nil {
		return api.RestContents{}, err
	}
	defer rows.Close()
	results := []api.RestContent{}
	path := "/wiki/rest/api/content/" + text(pageID) + "/child/attachment"
	var next *string
	for rows.Next() {
		if len(results) == limit {
			n := childrenFrom(r, path, start+limit, limit)
			next = &n
			break
		}
		var id, size int64
		var title, status, comment, mediaType string
		var num int
		var when time.Time
		if err := rows.Scan(&id, &title, &status, &num, &when, &comment, &size, &mediaType); err != nil {
			return api.RestContents{}, err
		}
		webui := "/pages/" + text(pageID)
		dl := auth.Path + "/attachments/" + text(id) + "/download?version=" + text(int64(num))
		msg := comment
		results = append(results, api.RestContent{
			Id:         text(id),
			Type:       "attachment",
			Status:     status,
			Title:      title,
			Version:    &api.RestVersion{Number: num, When: when, Message: &msg},
			Extensions: &api.RestFile{MediaType: mediaType, FileSize: size, Comment: comment},
			UnderscoreLinks: api.RestLinks{
				Webui:    &webui,
				Download: &dl,
			},
		})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return api.RestContents{}, err
	}
	return api.RestContents{
		Results:         results,
		Start:           start,
		Limit:           limit,
		Size:            len(results),
		UnderscoreLinks: s.listLinks(r, path, next),
	}, nil
}

func (s *Service) collectPages(ctx context.Context, r *http.Request, u auth.User, rows pgx.Rows, wantDoc bool, start, limit int, exp map[string]bool) (api.RestContents, error) {
	defer rows.Close()
	var found []*pageRow
	var next *string
	size := 0
	for rows.Next() {
		p, err := scanPage(rows, wantDoc)
		if err != nil {
			return api.RestContents{}, err
		}
		size += len(p.document)
		if n := len(found); n == limit || (n > 0 && size > maxInAnswer) {
			nxt := nextOffset(r, start, n)
			next = &nxt
			break
		}
		found = append(found, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return api.RestContents{}, err
	}
	results := make([]api.RestContent, 0, len(found))
	for _, p := range found {
		item, err := s.buildContent(ctx, r, u, p, exp)
		if err != nil {
			return api.RestContents{}, err
		}
		results = append(results, item)
	}
	return api.RestContents{
		Results:         results,
		Start:           start,
		Limit:           limit,
		Size:            len(results),
		UnderscoreLinks: s.listLinks(r, r.URL.EscapedPath(), next),
	}, nil
}

func (s *Service) listContent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := httpapi.ReadQuery(r)
	kind := q.OneOf("type", "page")
	if kind == "" {
		kind = "page"
	}
	var spaceKey, title *string
	if q.Has("spaceKey") {
		v := q.Text("spaceKey")
		spaceKey = &v
	}
	if q.Has("title") {
		v := q.Text("title")
		title = &v
	}
	statuses := q.Several("status", "current", "archived", "trashed")
	if statuses == nil {
		statuses = []string{"current"}
	}
	exp := parseExpand(q, contentExpandable)
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	wantDoc := hasAny(exp, "body", "body.storage")
	rows, err := s.DB.Query(r.Context(), pageSelect(wantDoc)+pageFrom+"p.version"+pageJoins+`
		WHERE`+access.VisiblePage+`
		AND ($2::text IS NULL OR lower(s.key) = lower($2))
		AND ($3::text IS NULL OR p.title = $3)
		AND p.status = ANY($4)
		ORDER BY p.id ASC LIMIT $5 OFFSET $6`, u.ID, spaceKey, title, statuses, limit+1, start)
	if err != nil {
		return err
	}
	answer, err := s.collectPages(r.Context(), r, u, rows, wantDoc, start, limit, exp)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}

func parseAncestors(ancestors *[]api.RestAncestorRef, problems map[string]string) *int64 {
	if ancestors == nil || len(*ancestors) == 0 {
		return nil
	}
	var parent *int64
	for _, a := range *ancestors {
		if a.Type != nil && *a.Type != "page" {
			problems["ancestors"] = "Only page ancestors are supported."
			return nil
		}
		id, ok := httpapi.ParseID(a.Id)
		if !ok {
			problems["ancestors"] = "Every ancestor id must be a number."
			return nil
		}
		v := id
		parent = &v
	}
	return parent
}

var writtenExpand = map[string]bool{
	"body.storage": true,
	"space":        true,
	"version":      true,
	"ancestors":    true,
	"history":      true,
}

const (
	maxPropKey   = 255
	maxPropValue = 64 << 10
	maxProps     = 100
)

func checkProperties(meta *api.RestContentMetadataWrite, problems map[string]string) map[string]string {
	if meta == nil || meta.Properties == nil || len(*meta.Properties) == 0 {
		return nil
	}
	if len(*meta.Properties) > maxProps {
		problems["metadata"] = "A page can have at most 100 properties."
		return nil
	}
	out := make(map[string]string, len(*meta.Properties))
	for k, v := range *meta.Properties {
		if k == "" || utf8.RuneCountInString(k) > maxPropKey || !utf8.ValidString(k) || strings.ContainsRune(k, 0) {
			problems["metadata"] = "Each property key must have 1 to 255 valid characters."
			return nil
		}
		if len(v.Value) == 0 || len(v.Value) > maxPropValue || !utf8.Valid(v.Value) || strings.ContainsRune(string(v.Value), 0) {
			problems["metadata"] = "Each property value must be valid JSON of at most 64 KiB."
			return nil
		}
		out[k] = string(v.Value)
	}
	return out
}

// saveProperties runs in the transaction that writes the page, so that a program
// that is refused has changed nothing.
func saveProperties(ctx context.Context, tx pgx.Tx, pageID int64, userID string, props map[string]string) error {
	if len(props) == 0 {
		return nil
	}
	for k, v := range props {
		if _, err := tx.Exec(ctx, `INSERT INTO page_properties (page_id, key, value, author_id)
			VALUES ($1, $2, $3::json, $4)
			ON CONFLICT (page_id, attachment_id, key) DO UPDATE SET value = excluded.value, version = page_properties.version + 1, author_id = excluded.author_id, created_at = now()`,
			pageID, k, v, userID); err != nil {
			return err
		}
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM page_properties WHERE page_id = $1 AND attachment_id IS NULL", pageID).Scan(&count); err != nil {
		return err
	}
	if count > maxProps {
		return httpapi.Invalid(map[string]string{"metadata": "A page can have at most 100 properties."})
	}
	return nil
}

func (s *Service) createContent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	body, err := httpapi.ReadKnownUpTo[api.RestContentCreate](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if body.Type != "page" {
		problems["type"] = "Only page content is supported here."
	}
	if body.Status != nil && *body.Status != "current" {
		problems["status"] = "Only current pages can be created yet."
	}
	title := pages.CheckTitle(body.Title, problems)
	if body.Space.Key == "" {
		problems["space"] = "Enter a space key."
	}
	parent := parseAncestors(body.Ancestors, problems)
	doc := pages.ReadBody(body.Body, problems)
	props := checkProperties(body.Metadata, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	sp, err := s.spaceByKey(r.Context(), u.ID, body.Space.Key)
	if err == errMissingSpace {
		return httpapi.Invalid(map[string]string{"space": "There is no such space."})
	}
	if err != nil {
		return err
	}
	id, err := pages.Create(r.Context(), s.DB, u, sp.id, parent, false, title, doc, func(tx pgx.Tx, id int64) error {
		return saveProperties(r.Context(), tx, id, u.ID, props)
	})
	if err != nil {
		return err
	}
	p, err := s.findPage(r.Context(), u.ID, id, 0, true)
	if err != nil {
		return err
	}
	out, err := s.buildContent(r.Context(), r, u, p, writtenExpand)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) getContent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	statuses := q.Several("status", "current", "archived", "trashed")
	version := q.Int("version", 0, 1, 1<<31-1)
	exp := parseExpand(q, contentExpandable)
	if err := q.Err(); err != nil {
		return err
	}
	wantDoc := hasAny(exp, "body", "body.storage")
	p, err := s.findPage(r.Context(), u.ID, id, version, wantDoc)
	if err != nil {
		return err
	}
	if statuses != nil && !slices.Contains(statuses, p.status) {
		return errMissingPage
	}
	out, err := s.buildContent(r.Context(), r, u, p, exp)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) updateContent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	if err := httpapi.ReadQuery(r).Err(); err != nil {
		return err
	}
	body, err := httpapi.ReadKnownUpTo[api.RestContentUpdate](w, r, maxBody)
	if err != nil {
		return err
	}
	problems := map[string]string{}
	if body.Id != nil && *body.Id != r.PathValue("id") {
		problems["id"] = "It must be the page in the address."
	}
	if body.Type != "page" {
		problems["type"] = "Only page content is supported here."
	}
	if body.Status != nil && *body.Status != "current" {
		problems["status"] = "Only current pages can be changed yet."
	}
	title := pages.CheckTitle(body.Title, problems)
	message := pages.CheckMessage(body.Version.Message, problems)
	if body.Version.CreatedAt != nil || body.Version.AuthorId != nil {
		problems["version"] = "The server sets createdAt and authorId."
	}
	parent := parseAncestors(body.Ancestors, problems)
	doc := pages.ReadBody(body.Body, problems)
	props := checkProperties(body.Metadata, problems)
	if len(problems) > 0 {
		return httpapi.Invalid(problems)
	}
	var spaceKey *string
	if body.Space != nil && body.Space.Key != nil {
		spaceKey = body.Space.Key
	}
	minor := body.Version.MinorEdit != nil && *body.Version.MinorEdit
	if err := pages.Update(r.Context(), s.DB, u, id, body.Version.Number, title, doc, message, minor, spaceKey, parent, func(tx pgx.Tx) error {
		return saveProperties(r.Context(), tx, id, u.ID, props)
	}); err != nil {
		return err
	}
	p, err := s.findPage(r.Context(), u.ID, id, 0, true)
	if err != nil {
		return err
	}
	out, err := s.buildContent(r.Context(), r, u, p, writtenExpand)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) deleteContent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	status := q.OneOf("status", "trashed")
	if err := q.Err(); err != nil {
		return err
	}
	if err := pages.Delete(r.Context(), s.DB, u, id, status == "trashed"); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) loadChildPages(ctx context.Context, r *http.Request, u auth.User, parentID int64, start, limit int, exp map[string]bool) (api.RestContents, error) {
	wantDoc := hasAny(exp, "body", "body.storage")
	rows, err := s.DB.Query(ctx, pageSelect(wantDoc)+pageFrom+"p.version"+pageJoins+`
		WHERE`+access.VisiblePage+` AND p.parent_id = $2 AND p.status = 'current'
		ORDER BY p.place, p.id LIMIT $3 OFFSET $4`, u.ID, parentID, limit+1, start)
	if err != nil {
		return api.RestContents{}, err
	}
	found, err := s.collectPages(ctx, r, u, rows, wantDoc, start, limit, exp)
	if err != nil {
		return found, err
	}
	// The request may be for the parent, with these expanded. Their links are to
	// the list of children all the same.
	path := "/wiki/rest/api/content/" + text(parentID) + "/child/page"
	var next *string
	if found.UnderscoreLinks.Next != nil {
		n := childrenFrom(r, path, start+found.Size, limit)
		next = &n
	}
	found.UnderscoreLinks = s.listLinks(r, path, next)
	return found, nil
}

// childrenFrom is the address of the next part of a list of children. Only a
// request for that list has parameters that are about it.
func childrenFrom(r *http.Request, path string, start, limit int) string {
	values := url.Values{}
	if r.URL.Path == path && r.URL.Query().Has("expand") {
		values["expand"] = r.URL.Query()["expand"]
	}
	values.Set("start", strconv.Itoa(start))
	values.Set("limit", strconv.Itoa(limit))
	return path + "?" + values.Encode()
}

func (s *Service) listChildren(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	exp := parseExpand(q, contentExpandable)
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	}
	answer, err := s.loadChildPages(r.Context(), r, u, id, start, limit, exp)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, answer)
	return nil
}
