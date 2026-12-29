package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/sophidora/internal/access"
	"github.com/occupysaas/sophidora/internal/api"
	"github.com/occupysaas/sophidora/internal/auth"
	"github.com/occupysaas/sophidora/internal/httpapi"
	"github.com/occupysaas/sophidora/internal/pages"
)

var (
	historyExpandable = []string{"createdBy", "lastUpdated", "lastUpdated.by", "previousVersion", "previousVersion.by", "nextVersion", "nextVersion.by"}
	versionExpandable = []string{"by", "content"}
)

func (s *Service) scanVersionRow(row pgx.Row, viewer auth.User) (api.RestVersion, error) {
	var v api.RestVersion
	var msg, authorID, authorName, authorEmail string
	if err := row.Scan(&v.Number, &v.When, &msg, &v.MinorEdit, &authorID, &authorName, &authorEmail); err != nil {
		return v, err
	}
	by := restUser(authorID, authorName, authorEmail, viewer)
	v.By = &by
	v.Message = &msg
	return v, nil
}

func (s *Service) loadHistory(ctx context.Context, r *http.Request, u auth.User, pageID int64, currentVersion int) (api.RestHistory, error) {
	var latest int
	var createdAt time.Time
	var authorID, authorName, authorEmail string
	err := s.DB.QueryRow(ctx, `SELECT p.version, p.created_at, replace(p.author_id::text, '-', ''), u.name, coalesce(u.email, '')
		FROM pages p JOIN users u ON u.id = p.author_id WHERE p.id = $2 AND`+access.VisiblePage, u.ID, pageID).
		Scan(&latest, &createdAt, &authorID, &authorName, &authorEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return api.RestHistory{}, errMissingPage
	}
	if err != nil {
		return api.RestHistory{}, err
	}
	if currentVersion == 0 {
		currentVersion = latest
	}
	lastUpdated, err := s.scanVersionRow(s.DB.QueryRow(ctx, `SELECT v.number, v.created_at, v.message, v.minor,
		replace(v.author_id::text, '-', ''), u.name, coalesce(u.email, '')
		FROM page_versions v JOIN users u ON u.id = v.author_id WHERE v.page_id = $1 AND v.number = $2`, pageID, latest), u)
	if err != nil {
		return api.RestHistory{}, err
	}
	hist := api.RestHistory{
		Latest:          currentVersion == latest,
		CreatedBy:       restUser(authorID, authorName, authorEmail, u),
		CreatedDate:     createdAt,
		LastUpdated:     &lastUpdated,
		UnderscoreLinks: s.listLinks(r, "/wiki/rest/api/content/"+text(pageID)+"/history", nil),
	}
	prev, err := s.scanVersionRow(s.DB.QueryRow(ctx, `SELECT v.number, v.created_at, v.message, v.minor,
		replace(v.author_id::text, '-', ''), u.name, coalesce(u.email, '')
		FROM page_versions v JOIN users u ON u.id = v.author_id
		WHERE v.page_id = $1 AND v.number < $2 ORDER BY v.number DESC LIMIT 1`, pageID, currentVersion), u)
	if err == nil {
		hist.PreviousVersion = &prev
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return api.RestHistory{}, err
	}
	next, err := s.scanVersionRow(s.DB.QueryRow(ctx, `SELECT v.number, v.created_at, v.message, v.minor,
		replace(v.author_id::text, '-', ''), u.name, coalesce(u.email, '')
		FROM page_versions v JOIN users u ON u.id = v.author_id
		WHERE v.page_id = $1 AND v.number > $2 ORDER BY v.number ASC LIMIT 1`, pageID, currentVersion), u)
	if err == nil {
		hist.NextVersion = &next
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return api.RestHistory{}, err
	}
	return hist, nil
}

func (s *Service) getHistory(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	parseExpand(q, historyExpandable)
	if err := q.Err(); err != nil {
		return err
	}
	hist, err := s.loadHistory(r.Context(), r, u, id, 0)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, hist)
	return nil
}

func (s *Service) listVersions(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := httpapi.PathID(r)
	if err != nil {
		return err
	}
	q := httpapi.ReadQuery(r)
	parseExpand(q, versionExpandable)
	start, limit := q.Int("start", 0, 0, 1<<31-1), q.Int("limit", 25, 1, 250)
	if err := q.Err(); err != nil {
		return err
	}
	if err := pages.CanSee(r.Context(), s.DB, u.ID, id); err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `SELECT v.number, v.created_at, v.message, v.minor,
		replace(v.author_id::text, '-', ''), u.name, coalesce(u.email, '')
		FROM page_versions v JOIN users u ON u.id = v.author_id
		WHERE v.page_id = $1 ORDER BY v.number DESC LIMIT $2 OFFSET $3`, id, limit+1, start)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.RestVersion, error) {
		return s.scanVersionRow(row, u)
	})
	if err != nil {
		return err
	}
	var next *string
	if len(found) > limit {
		found = found[:limit]
		n := nextOffset(r, start, limit)
		next = &n
	}
	httpapi.JSON(w, http.StatusOK, api.RestVersions{
		Results:         found,
		Start:           start,
		Limit:           limit,
		Size:            len(found),
		UnderscoreLinks: s.listLinks(r, "/wiki/rest/api/content/"+text(id)+"/version", next),
	})
	return nil
}
